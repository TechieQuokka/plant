// Command plant is a CLI that predicts when to water indoor plants from
// their traits, pot, soil and the local weather forecast.
package main

import (
	"os"

	"github.com/TechieQuokka/plant/cmd"
)

func main() {
	os.Exit(cmd.Execute())
}
