package main

import "zm/procowner"

type listenerProof = procowner.Proof

func listener(pid, port int) (listenerProof, bool) { return procowner.Listener(pid, port) }
