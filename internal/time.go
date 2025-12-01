package internal

import (
	"fmt"
	"math"
	"syscall"
	"time"
	"unsafe"
)

// DelayTicker mengatur refresh rate tampilan UI (100ms).
const DelayTicker = 100 * time.Millisecond

// InitTime menginisialisasi Ticker untuk pembaruan tampilan.
// Pada tahap ini, kita menggunakan waktu OS asli, jadi tidak perlu offset acak.
func InitTime() *time.Ticker {
	return time.NewTicker(DelayTicker)
}

// DisplayTimer menampilkan waktu sistem operasi saat ini ke terminal.
// Digunakan oleh main loop untuk visualisasi jam berjalan.
func DisplayTime(cfg *Config) {
	// Mengambil waktu aktual dari OS (Source of Truth lokal sebelum sync)
	now := time.Now()
	formatted := now.Format("15:04:05.000")

	// Menampilkan dengan format rata kiri (%-50s) agar rapi saat overwrite (\r)
	fmt.Printf("\r[%s] Waktu Sistem (OS): %-50s", cfg.Name, formatted)
}

// --- STRUKTUR DATA NTP ---

// NTP merepresentasikan paket data standar untuk protokol NTP.
// Berisi 4 timestamp krusial untuk Algoritma Cristian.
type NTP struct {
	OriginTime      time.Time // T1: Waktu Klien mengirim request
	ReceiveTime     time.Time // T2: Waktu Server menerima request
	TransmitTime    time.Time // T3: Waktu Server mengirim balasan
	DestinationTime time.Time // T4: Waktu Klien menerima balasan
}

// SyncResult menyimpan hasil kalkulasi dari proses sinkronisasi
// untuk keperluan logging dan audit di UI.
type SyncResult struct {
	TimeBefore time.Time     // Waktu OS sebelum sync
	TimeAfter  time.Time     // Waktu OS setelah sync (jika berhasil)
	BestOffset time.Duration // Offset terbaik yang ditemukan (min RTT)
	MinRTT     time.Duration // Round Trip Time terendah (kualitas jaringan terbaik)
}

// christianAlgorithm mengimplementasikan logika matematika Cristian.
// Tujuan: Menghitung Latency jaringan (RTT) dan Perbedaan Waktu (Offset).
// Rumus Offset: ((T2 - T1) + (T3 - T4)) / 2
func christianAlgorithm(ntp NTP) (rtt time.Duration, offset time.Duration) {
	// Menghitung total waktu putaran dikurangi waktu pemrosesan di server.
	rtt = ntp.DestinationTime.Sub(ntp.OriginTime) - ntp.TransmitTime.Sub(ntp.ReceiveTime)

	// Menghitung rata-rata selisih waktu berangkat dan waktu pulang.
	offset = (ntp.ReceiveTime.Sub(ntp.OriginTime) + ntp.TransmitTime.Sub(ntp.DestinationTime)) / 2
	
	return rtt, offset
}

// ReceiveSyncTime adalah handler untuk Sisi Server.
// Bertugas mengisi timestamp T2 dan T3 berdasarkan waktu server saat ini.
func ReceiveSyncTime(req Request, res Response) {
	var receivedNTP NTP
	req.Decode(&receivedNTP)

	// Server bertindak sebagai "Reference Clock".
	// Kita mengambil waktu OS server saat ini untuk T2 dan T3.
	// Dalam simulasi ini, processing time dianggap 0, jadi T2 == T3.
	now := time.Now()
	receivedNTP.ReceiveTime = now  // T2
	receivedNTP.TransmitTime = now // T3

	// Mengirimkan paket kembali ke klien
	res.Send(receivedNTP)
}

// --- WINDOWS API INTERACTION (KERNEL32) ---

// SystemTime adalah struktur data C-style yang dibutuhkan oleh Windows API.
// Digunakan untuk memetakan time.Time Go ke format yang dimengerti Kernel Windows.
type SystemTime struct {
	Year         uint16
	Month        uint16
	DayOfWeek    uint16
	Day          uint16
	Hour         uint16
	Minute       uint16
	Second       uint16
	Milliseconds uint16
}

// updateWindowsClock melakukan System Call ke kernel32.dll
// untuk mengubah waktu sistem operasi secara paksa.
// PERINGATAN: Membutuhkan akses Administrator (Run as Admin).
func updateWindowsClock(newTime time.Time) error {
	// 1. Load Dynamic Link Library (DLL) Windows Kernel
	kernel32, err := syscall.LoadDLL("kernel32.dll")
	if err != nil {
		return err
	}
	
	// 2. Cari prosedur 'SetSystemTime' di dalam DLL
	procSetSystemTime, err := kernel32.FindProc("SetSystemTime")
	if err != nil {
		return err
	}

	// 3. Konversi waktu ke UTC.
	// PENTING: Windows API SetSystemTime mengharapkan waktu dalam format UTC,
	// bukan waktu lokal. Windows akan mengurus konversi ke WIB/Lokal sendiri.
	t := newTime.UTC()

	sysTime := SystemTime{
		Year:         uint16(t.Year()),
		Month:        uint16(t.Month()),
		DayOfWeek:    uint16(t.Weekday()),
		Day:          uint16(t.Day()),
		Hour:         uint16(t.Hour()),
		Minute:       uint16(t.Minute()),
		Second:       uint16(t.Second()),
		Milliseconds: uint16(t.Nanosecond() / 1000000),
	}

	// 4. Lakukan System Call dengan pointer unsafe ke struct SystemTime.
	// r1 mengembalikan status eksekusi (non-zero berarti sukses).
	r1, _, err := procSetSystemTime.Call(uintptr(unsafe.Pointer(&sysTime)))
	if r1 == 0 {
		return fmt.Errorf("akses ditolak atau gagal set waktu: %v", err)
	}
	
	return nil
}

// --- CLIENT ORCHESTRATOR ---

// RequestSyncTime adalah fungsi utama Klien untuk memulai sinkronisasi.
// Melakukan polling ke semua upstream, memilih yang terbaik (Jitter Filter),
// dan menerapkan waktu baru ke OS.
func RequestSyncTime(upstreams []string) SyncResult {
	// Snapshot waktu sebelum sinkronisasi untuk laporan log
	result := SyncResult{
		TimeBefore: time.Now(),
	}

	// Inisialisasi variabel filter Jitter.
	// Kita mencari RTT seminimal mungkin (High Precision).
	minRTT := time.Duration(math.MaxInt64)
	bestOffset := time.Duration(0)

	// Loop Redundansi: Meminta waktu ke setiap server upstream yang tersedia
	for _, upstream := range upstreams {
		// T1: Catat waktu OS Klien saat mulai (Origin)
		ntp := NTP{
			OriginTime: time.Now(),
		}

		// Mengirim paket via UDP (Blocking call dengan timeout)
		// ntp akan diisi T2 dan T3 oleh server
		ReqUDP(upstream, ntp, &ntp)

		// T4: Catat waktu OS Klien saat selesai menerima balasan (Destination)
		ntp.DestinationTime = time.Now()
		
		// Kalkulasi Algoritma Cristian
		rtt, offset := christianAlgorithm(ntp)

		// Filter Jitter Sederhana:
		// Jika RTT koneksi ini lebih kecil dari yang pernah ditemukan sebelumnya,
		// maka offset dari server inilah yang dianggap paling akurat.
		if rtt < minRTT {
			minRTT = rtt
			bestOffset = offset
		}
	}

	// Jika berhasil mendapatkan setidaknya satu respon valid (minRTT berubah)
	if minRTT != time.Duration(math.MaxInt64) {
		// Hitung target waktu baru: Waktu Sekarang + Offset Terbaik
		targetTime := time.Now().Add(bestOffset)
		
		// EKSEKUSI KRITIS: Mengubah jam Windows
		err := updateWindowsClock(targetTime)
		if err != nil {
			fmt.Printf("\n[SYSTEM ERROR] Gagal update jam Windows: %v\n", err)
		}
	}

	// Mengisi hasil akhir untuk ditampilkan di UI
	result.MinRTT = minRTT
	result.BestOffset = bestOffset
	result.TimeAfter = time.Now() // Mengambil waktu OS terbaru (yang sudah berubah)

	return result
}