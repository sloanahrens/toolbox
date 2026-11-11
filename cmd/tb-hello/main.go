// Command tb-hello proves the toolbox build, gate and install path; it is the
// first command the ratchet checks and goes when the first real port lands.
//
// Class: operator tool. Owner: overseer. Reads: nothing. Writes: nothing.
package main

import "fmt"

func main() { fmt.Println("toolbox: ok") }
