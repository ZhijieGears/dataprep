package main

import (
	"github.com/ZhijieGears/dataprep/bench/adapt/golars"
	"github.com/ZhijieGears/dataprep/bench/footprint/measure"
)

func main() { measure.Run("拆分", golars.PrepareSplit, golars.Split) }
