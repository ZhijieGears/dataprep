package main

import (
	"github.com/ZhijieGears/dataprep/bench/adapt/own"
	"github.com/ZhijieGears/dataprep/bench/footprint/measure"
)

func main() { measure.Run("单位与日期（调 D1）", own.PrepareNormalize, own.Normalize) }
