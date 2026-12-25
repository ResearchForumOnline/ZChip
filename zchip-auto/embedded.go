package main

import _ "embed"

//go:embed certificates.json
var stockCertificates []byte

//go:embed zchip-mind.v14
var stockMind []byte
