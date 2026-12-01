package model

import "math"

const (
	DefaultPriceBaseUnits  = 1
	DefaultPriceScaleUnits = 100
)

type PricePolicy struct {
	Base        Credits
	ScalePoints int64
}

func DefaultPricePolicy() PricePolicy {
	return PricePolicy{
		Base:        CreditsFromUnits(DefaultPriceBaseUnits),
		ScalePoints: DefaultPriceScaleUnits,
	}
}

func (p PricePolicy) Price(score float64) Credits {
	points := int64(math.Round(score * float64(p.ScalePoints)))
	price := p.Base + CreditsFromUnits(points)
	if price < p.Base {
		return p.Base
	}

	return price
}
