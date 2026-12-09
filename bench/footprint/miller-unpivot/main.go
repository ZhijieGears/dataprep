package main

import (
	"github.com/ZhijieGears/dataprep/bench/adapt/miller"
	"github.com/ZhijieGears/dataprep/bench/footprint/measure"
)

func main() { measure.Run("逆透视", miller.PrepareUnpivot, miller.Unpivot) }
