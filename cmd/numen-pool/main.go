package main

import (
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	logging "github.com/ipfs/go-log/v2"
	"github.com/numen-network/numen-pool/engine/numen"
	"github.com/numen-network/numen-pool/pool"
	"github.com/numen-network/numen-pool/utils"
)

var log = logging.Logger("main")

const defaultConfigFileName = "config.numen.json"

var (
	configFileName      = flag.String("c", defaultConfigFileName, "configuration file for pool")
	logLevel            = flag.String("l", "info", "log level")
	checkWalletRotation = flag.Bool("check-wallet-rotation", false, "offline check that the original reward wallet ledger has no unresolved candidates or unpaid miner credits")
)

func main() {
	flag.Parse()
	lvl, err := logging.LevelFromString(*logLevel)
	if err != nil {
		panic(err)
	}
	logging.SetAllLoggers(lvl)

	if !utils.FileExists(*configFileName) {
		log.Panic("the config file " + *configFileName + " does not exist")
	}
	raw, err := os.ReadFile(*configFileName)
	if err != nil {
		log.Panic(err)
	}
	conf, err := pool.DecodeConfig(raw)
	if err != nil {
		log.Panic(err)
	}

	if *checkWalletRotation {
		if err := numen.CheckWalletRotation(conf); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Println("Original ledger settled; eligible for an archived wallet rotation.")
		return
	}
	p := pool.NewEnginePool(conf)
	p.Init()
	if err := p.EnableReload(*configFileName, raw); err != nil {
		log.Panic(err)
	}

	// SIGHUP re-reads the configuration file and applies what can change at
	// runtime (ports, banning, API access settings).
	reload := make(chan os.Signal, 1)
	signal.Notify(reload, syscall.SIGHUP)
	for range reload {
		p.Reload("signal", "")
	}
}
