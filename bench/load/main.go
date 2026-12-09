package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/ZhijieGears/calendar"
	gearkit "github.com/ZhijieGears/gearkit/go"
	"github.com/ZhijieGears/gearkit/go/datapack"
	"github.com/ZhijieGears/gearkit/go/datapack/build"
	"github.com/ZhijieGears/quantity"

	"github.com/ZhijieGears/devkit/go/bench"

	"github.com/ZhijieGears/dataprep"
	"github.com/ZhijieGears/dataprep/data"
)

func main() {
	dir, err := installed()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	needs, err := neededInstalled()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	bench.Load(func(lazy bool) (bench.Units, error) {
		c := gearkit.LoadModes()["eager"]
		if lazy {
			c = gearkit.LoadModes()["lazy"]
		}
		c.Needs = needs
		_, units, err := dataprep.New(dir, c)
		return units, err
	})
}

// neededInstalled installs the data of the Gears of gear.yaml needs, each in its own directory as launchpad's setup
// does (launchpad docs/platform/gears.md section 3.3).
func neededInstalled() (map[string]gearkit.Needed, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	out := map[string]gearkit.Needed{}
	for name, m := range map[string][]byte{"quantity": quantity.Manifest, "calendar": calendar.Manifest} {
		dir := filepath.Join(cache, "gears", "load", "dataprep-needs", name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
		if err := datapack.Install(dir, m); err != nil {
			return nil, err
		}
		out[name] = gearkit.Needed{Data: dir}
	}
	return out, nil
}

func installed() (string, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(cache, "gears", "load", "dataprep")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	if err := datapack.Install(dir, dataprep.Manifest); err != nil {
		return "", err
	}
	m, err := datapack.ParseManifest(dataprep.Manifest)
	if err != nil {
		return "", err
	}
	for _, p := range m.Provided {
		csv := filepath.Join("..", "tests", "data", p.Name+".csv")
		if err := build.Run(dataprep.Manifest, data.Recipes(), []string{"csv", p.Name, csv, dir}, io.Discard); err != nil {
			return "", fmt.Errorf("the table %s the project provides, from the sample rows %s: %w", p.Name, csv, err)
		}
	}
	return dir, nil
}
