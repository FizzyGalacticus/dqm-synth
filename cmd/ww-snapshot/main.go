// Command ww-snapshot refreshes the Withered World data embedded in
// dqm-synth. It fetches game8's monster list and every monster's page, and
// writes the condensed result for internal/game8/withered to embed.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"

	"github.com/FizzyGalacticus/dqm-synth/internal/game8/withered"
)

func main() {
	out := flag.String("o", "internal/game8/withered/snapshot/withered-world.json", "file to write")
	listURL := flag.String("list-url", withered.DefaultListURL, "game8 mapping with the monster list")
	referer := flag.String("referer", withered.DefaultReferer, "Referer header game8 requires")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, *out, *listURL, *referer); err != nil {
		fmt.Fprintln(os.Stderr, "ww-snapshot:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, out, listURL, referer string) error {
	client := withered.NewClient(withered.WithListURL(listURL), withered.WithReferer(referer))
	data, err := client.FetchData(ctx)
	if err != nil {
		return err
	}
	// Building checks the data is usable before it replaces the snapshot.
	b, err := withered.Build(data)
	if err != nil {
		return err
	}
	raw, err := withered.EncodeData(data)
	if err != nil {
		return err
	}
	if err := os.WriteFile(out, raw, 0o644); err != nil {
		return err
	}
	fmt.Printf("wrote %s: %d monsters, %d pages\n", out, b.Len(), len(data.Pages))
	return nil
}
