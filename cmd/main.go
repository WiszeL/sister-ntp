package main

import (
	"bufio"
	"fmt"
	"os"
	"sister-ntp/internal"
	"time"
)

// Read for input
func syncInput(syncCh chan<- bool) {
	scanner := bufio.NewScanner(os.Stdin)

	for scanner.Scan() {
		if scanner.Text() == "" {
			syncCh <- true
		}
	}
}

func displayHeader(cfg *internal.Config) {
	// Title and info
	fmt.Printf("------------------------------------------------------------------\n")
	fmt.Printf("| Program Simulasi NTP Kelompok 6 | Name: %s | Bind to: %s| Strata atas: %v |\n", cfg.Name, cfg.Bind, cfg.Upstreams)
	fmt.Printf("------------------------------------------------------------------\n")

	// Instruction
	fmt.Printf("------------------------------------------------------------------\n")
	if len(cfg.Upstreams) > 0 {
		fmt.Printf("Tekan tombol 'Enter' untuk mensikronisasi ke strata atas\n")
	} else {
		fmt.Printf("Kamu tidak memiliki strata atas! Kemungkinan Strata 0!\n")
	}
	fmt.Printf("------------------------------------------------------------------\n")
}

func main() {
	// Config
	cfg, err := internal.GetConfig()
	if err != nil {
		panic(err)
	}

	// Start the time and ticker
	ticker := internal.InitTime()
	defer ticker.Stop()

	// Header
	displayHeader(&cfg)

	// Start server
	if cfg.Bind != "None" {
		go internal.ListenUDP(&cfg, internal.ReceiveSyncTime)

		fmt.Printf("Listening on UDP %s\n", cfg.Bind)
	}

	// Input for sync
	syncCh := make(chan bool)
	go syncInput(syncCh)

	// Loop
	logCounter := 1
	for {
		// Each 1second, display the time
		select {
		case <-ticker.C:
			internal.DisplayTime(&cfg)

		case <-syncCh:
			if len(cfg.Upstreams) == 0 {
				fmt.Printf("No upstreams configured. Exiting...\n")
				os.Exit(1)
			}

			ticker.Stop()

			// To keep the display time stays
			fmt.Printf("\033[1A")
			fmt.Printf("\033[2K")

			// Sync
			result := internal.RequestSyncTime(cfg.Upstreams)

			// Adds log
			fmt.Printf("%d. Waktu sebelum: %s | (Christian + Jitter -> Offset: %s; RTT: %s) | Waktu Setelah Sinkron: %s\n",
				logCounter,
				result.TimeBefore.Format("15:04:05"),
				result.BestOffset.Round(time.Millisecond),
				result.MinRTT.Round(time.Millisecond),
				result.TimeAfter.Format("15:04:05"),
			)
			logCounter++
			ticker.Reset(internal.DelayTicker)
		}
	}
}
