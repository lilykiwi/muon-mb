// importstats runs the tauon import by hand and prints what happened.
package main

import (
	"fmt"
	"os"

	"muon/internal/stats"
)

func main() {
	res, err := stats.Run()
	fmt.Printf("folder: %s\ntracks: %d, loved: %d, rated: %d\nnew snapshot: %t\n",
		res.Folder, res.Tracks, res.Loved, res.Rated, res.Wrote)
	if err != nil {
		fmt.Println("error:", err)
		os.Exit(1)
	}
}
