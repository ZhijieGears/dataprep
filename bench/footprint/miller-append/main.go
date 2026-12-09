package main

import (
	"github.com/ZhijieGears/dataprep/bench/adapt/miller"
	"github.com/ZhijieGears/dataprep/bench/footprint/measure"
)

func main() { measure.Run("追加合并", miller.PrepareMerge, miller.Append) }
