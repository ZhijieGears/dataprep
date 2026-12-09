package main

import (
	"github.com/ZhijieGears/dataprep/bench/adapt/own"
	"github.com/ZhijieGears/dataprep/bench/footprint/measure"
)

func main() { measure.Run("拆分", own.PrepareSplit, own.Split) }
