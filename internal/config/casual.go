package config

// Steps and threshold use tenths of a level.
type CasualConfig struct {
	CalibrationGames int `yaml:"calibration_games"`
	CalibrationStep  int `yaml:"calibration_step"`
	NormalStep       int `yaml:"normal_step"`
	Threshold        int `yaml:"threshold"`
}

func (c CasualConfig) Defaults() CasualConfig {
	setDefaultInt(&c.CalibrationGames, 20)
	setDefaultInt(&c.CalibrationStep, 3)
	setDefaultInt(&c.NormalStep, 2)
	setDefaultInt(&c.Threshold, 6)
	return c
}

func (c CasualConfig) Valid() bool {
	c = c.Defaults()
	return c.CalibrationGames > 0 && c.NormalStep > 0 && c.NormalStep <= c.CalibrationStep && c.CalibrationStep <= 5 && c.Threshold >= 6 && c.Threshold <= 10
}
