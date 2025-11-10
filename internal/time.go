package internal

import (
	"fmt"
	"math"
	"math/rand"
	"time"
)

var simulatedTime time.Time

const DelayTicker = 100 * time.Millisecond

func InitTime() *time.Ticker {
	// Randomize by -30mins to +30mins
	randOffsetSecs := rand.Intn(3600) - 1800
	randOffset := time.Duration(randOffsetSecs) * time.Second
	simulatedTime = time.Now().Add(randOffset)

	// Create ticker
	ticker := time.NewTicker(DelayTicker)

	return ticker
}

func DisplayTime(cfg *Config) {
	// Notify
	simulatedTime = simulatedTime.Add(DelayTicker)
	formatted := simulatedTime.Format("15:04:05.000")

	// Display
	fmt.Printf("\r[%s] Waktu simulasi: %-50s", cfg.Name, formatted)
}

type NTP struct {
	OriginTime      time.Time
	ReceiveTime     time.Time
	TransmitTime    time.Time
	DestinationTime time.Time
}

type SyncResult struct {
	TimeBefore time.Time
	TimeAfter  time.Time
	BestOffset time.Duration
	MinRTT     time.Duration
}

func christianAlgorithm(ntp NTP) (rtt time.Duration, offset time.Duration) {
	rtt = ntp.DestinationTime.Sub(ntp.OriginTime) - ntp.TransmitTime.Sub(ntp.ReceiveTime)
	offset = (ntp.ReceiveTime.Sub(ntp.OriginTime) + ntp.TransmitTime.Sub(ntp.DestinationTime)) / 2

	return rtt, offset
}

func ReceiveSyncTime(req Request, res Response) {
	// Receive NTP
	var receivedNTP NTP
	req.Decode(&receivedNTP)

	// Change the NTP
	receivedNTP.ReceiveTime = simulatedTime
	receivedNTP.TransmitTime = simulatedTime

	// Send back NTP
	res.Send(receivedNTP)
}

func RequestSyncTime(upstreams []string) SyncResult {
	result := SyncResult{
		TimeBefore: simulatedTime,
	}

	// For Jitter, find the minimum latency/RTT
	minRTT := time.Duration(math.MaxInt64)
	bestOffset := time.Duration(0)

	// Get RTT for each upstreams and sync with christian
	for _, upstream := range upstreams {
		// This NTP will be both init and final NTP
		ntp := NTP{
			OriginTime: simulatedTime,
		}

		// Request, and the response should have T2 and T3 set by the server
		ReqUDP(upstream, ntp, &ntp)

		// Now time and calculate for christian
		ntp.DestinationTime = simulatedTime
		rtt, offset := christianAlgorithm(ntp)

		// Simple Jitter -> Find the minimum latency/RTT
		minRTT = min(minRTT, rtt)
		if minRTT == rtt {
			bestOffset = offset
		}
	}

	// Sync
	simulatedTime = simulatedTime.Add(bestOffset)

	// Result
	result.MinRTT = minRTT
	result.BestOffset = bestOffset
	result.TimeAfter = simulatedTime

	return result
}
