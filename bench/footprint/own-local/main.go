package main

import (
	"github.com/ZhijieGears/dataprep/bench/adapt/own"
	"github.com/ZhijieGears/dataprep/bench/footprint/measure"
)

func main() {
	measure.Run("空白、大小写与 Unicode 规范化", own.PrepareNormalize, own.Normalize)
}
