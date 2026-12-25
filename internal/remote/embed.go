// Package remote trzyma skrypt serwerowy Baldura (wysyłany na każdą maszynę przy połączeniu).
package remote

import _ "embed"

//go:embed baldur.sh
var Script []byte
