package main

import (
	"github.com/ZhijieGears/dataprep/bench/adapt/own"
	"github.com/ZhijieGears/dataprep/bench/footprint/measure"
)

func main() { measure.Run("逐行校验", own.PrepareValidate, own.Validate) }
