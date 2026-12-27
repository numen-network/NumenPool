package main

import (
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"unicode"
	"unicode/utf8"

	logging "github.com/ipfs/go-log/v2"
	"github.com/numen-network/numen-pool/engine/numen"
	"github.com/numen-network/numen-pool/pool"
	"github.com/numen-network/numen-pool/utils"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/term"
)

var log = logging.Logger("main")

const defaultConfigFileName = "config.numen.json"

var (
	configFileName      = flag.String("c", defaultConfigFileName, "configuration file for pool")
	logLevel            = flag.String("l", "info", "log level")
	checkWalletRotation = flag.Bool("check-wallet-rotation", false, "offline check that the original reward wallet ledger has no unresolved candidates or unpaid miner credits")
	hashAdminPassword   = flag.Bool("hash-admin-password", false, "read an administrator password from the terminal and print its bcrypt hash")
)

func main() {
	flag.Parse()
	if *hashAdminPassword {
		if err := printAdminPasswordHash(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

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

func printAdminPasswordHash() error {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return fmt.Errorf("use an interactive terminal to enter the administrator password")
	}
	fmt.Fprint(os.Stderr, "Administrator password (8+ characters, max 72 bytes): ")
	password, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return err
	}
	defer clear(password)
	if err := validateAdminPassword(password); err != nil {
		return err
	}
	fmt.Fprint(os.Stderr, "Confirm password: ")
	confirmation, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return err
	}
	defer clear(confirmation)
	if string(password) != string(confirmation) {
		return fmt.Errorf("passwords do not match")
	}
	hash, err := bcrypt.GenerateFromPassword(password, 12)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(os.Stdout, string(hash))
	return err
}

func validateAdminPassword(password []byte) error {
	if !utf8.Valid(password) || utf8.RuneCount(password) < 8 || len(password) > 72 {
		return fmt.Errorf("use at least 8 characters and at most 72 bytes")
	}
	var upper, lower, special bool
	for _, r := range string(password) {
		upper = upper || unicode.IsUpper(r)
		lower = lower || unicode.IsLower(r)
		special = special || unicode.IsPunct(r) || unicode.IsSymbol(r)
	}
	if !upper || !lower || !special {
		return fmt.Errorf("include an uppercase letter, lowercase letter and special character")
	}
	return nil
}
