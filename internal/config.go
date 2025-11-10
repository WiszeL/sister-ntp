package internal

import (
	"errors"
	"flag"
	"strings"
)

type Config struct {
	Name      string
	Bind      string
	Upstreams []string
}

func GetConfig() (Config, error) {
	nameArgs := flag.String("name", "Stratum X", "Name of the NTP simulation program")
	bindArgs := flag.String("bind", "None", "If as server, should Bind to what port?")
	upstreamArgs := flag.String("upstream", "", "If as client, to whom should it requests to? Can be multiple, split by comma")
	flag.Parse()

	name := *nameArgs
	bind := *bindArgs

	var upstreams []string
	if *upstreamArgs != "" {
		upstreams = strings.Split(*upstreamArgs, ",")
	}

	if bind == "" && len(upstreams) == 0 {
		return Config{}, errors.New("program harus menjadi salah satu client atau server")
	}

	return Config{name, bind, upstreams}, nil
}
