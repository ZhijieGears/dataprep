package main

import (
	"github.com/ZhijieGears/dataprep/bench/adapt/sqlite"
	"github.com/ZhijieGears/dataprep/bench/footprint/measure"
)

func main() { measure.Run("字段与码值映射", sqlite.PrepareMap, sqlite.Map) }
