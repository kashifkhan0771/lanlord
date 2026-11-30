package wifiscan

import "context"

// Fake returns a made-up busy neighborhood, for demo mode.
func Fake(context.Context) (Result, error) {
	nets := []Network{
		{SSID: "FakeNet", Channel: 6, Band: "2.4ghz", Strength: 90, Current: true},
		{SSID: "FakeNet-5G", Channel: 36, Band: "5ghz", Strength: 85},
	}
	for i, ch := range []int{1, 1, 3, 6, 6, 6, 7, 11, 36, 36, 40, 149} {
		nets = append(nets, Network{Channel: ch, Band: BandOf(ch), Strength: 20 + 7*i%60})
	}
	return Result{Networks: nets, Allowed: []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 36, 40, 44, 48, 149, 153, 157, 161, 165}}, nil
}
