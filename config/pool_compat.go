package config

import "encoding/json"

func NormalizePoolMode(s string) string {
	if s == "pplns" {
		return "pool"
	}
	return s
}
func (o *NumenAccountingOptions) UnmarshalJSON(b []byte) error {
	type plain NumenAccountingOptions
	var v struct {
		*plain
		Legacy  *uint32 `json:"pplnsMultiplier"`
		Current *uint32 `json:"poolMultiplier"`
	}
	v.plain = (*plain)(o)
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	if v.Current != nil {
		o.POOLMultiplier = *v.Current
	} else if v.Legacy != nil {
		o.POOLMultiplier = *v.Legacy
	}
	o.Mode = NormalizePoolMode(o.Mode)
	return nil
}
func (o *PortOptions) UnmarshalJSON(b []byte) error {
	type plain PortOptions
	if err := json.Unmarshal(b, (*plain)(o)); err != nil {
		return err
	}
	o.RewardMode = NormalizePoolMode(o.RewardMode)
	return nil
}
