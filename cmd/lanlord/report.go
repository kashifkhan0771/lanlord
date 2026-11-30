package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/kashifkhan0771/lanlord/internal/har"
)

func runReport(args []string) error {
	fs := flag.NewFlagSet("report", flag.ExitOnError)
	in := fs.String("har", "", "HAR file saved from the browser (required)")
	out := fs.String("out", "", "where to write the cleaned file (default: <name>.redacted.har)")
	host := fs.String("host", "", "router address to keep (default: the most used host in the file)")
	_ = fs.Parse(args)
	if *in == "" {
		return errors.New("usage: lanlord report --har file.har")
	}

	f, err := os.Open(*in)
	if err != nil {
		return err
	}
	h, err := har.Read(f)
	_ = f.Close()
	if err != nil {
		return err
	}
	if *host == "" {
		*host = har.Host(h)
	}
	if *host == "" {
		return errors.New("the file has no requests")
	}
	if *out == "" {
		*out = strings.TrimSuffix(*in, filepath.Ext(*in)) + ".redacted.har"
	}
	if abs(*out) == abs(*in) {
		return errors.New("--out must not be the input file, the original holds your password")
	}

	clean := har.Clean(h, *host)
	w, err := os.OpenFile(*out, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if err := har.Write(w, clean); err != nil {
		_ = w.Close()
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}

	tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "METHOD\tSTATUS\tTYPE\tSIZE\tPATH")
	for _, s := range har.Summarize(clean) {
		_, _ = fmt.Fprintf(tw, "%s\t%d\t%s\t%d\t%s\n", s.Method, s.Status, s.Type, s.Size, s.Path)
	}
	_ = tw.Flush()
	fmt.Printf("\nKept %d of %d requests to %s.\nWrote %s\n", len(clean.Log.Entries), len(h.Log.Entries), *host, *out)
	fmt.Println("Look through it before sharing: Wi-Fi names and device names are kept.")
	fmt.Printf("Then delete %s, it holds your router password.\n", *in)
	return nil
}

func abs(p string) string {
	a, err := filepath.Abs(p)
	if err != nil {
		return p
	}
	return a
}
