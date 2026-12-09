package main

import (
	"github.com/ZhijieGears/dataprep/bench/adapt/sqlite"
	"github.com/ZhijieGears/dataprep/bench/footprint/measure"
)

func main() { measure.Run("逆透视", sqlite.PrepareUnpivot, sqlite.Unpivot) }
