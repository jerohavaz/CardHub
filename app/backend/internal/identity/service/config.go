package service

import (
	"errors"
	"time"
)

type Config struct {
	OTPSecret           []byte
	OTPTTL              time.Duration
	ResendCooldown      time.Duration
	MaxAttempts         int
	RateWindow          time.Duration
	MaxRequestsPerEmail int64
	MaxRequestsGlobal   int64
	MaxFailuresPerEmail int64
	EmailChangeTTL      time.Duration
	RefreshTTL          time.Duration
}

func DefaultConfig(secret []byte, refreshTTL time.Duration) Config {
	return Config{
		OTPSecret:           secret,
		OTPTTL:              10 * time.Minute,
		ResendCooldown:      time.Minute,
		MaxAttempts:         5,
		RateWindow:          time.Hour,
		MaxRequestsPerEmail: 5,
		MaxRequestsGlobal:   120,
		MaxFailuresPerEmail: 15,
		EmailChangeTTL:      30 * time.Minute,
		RefreshTTL:          refreshTTL,
	}
}

func (c Config) Validate() error {
	switch {
	case len(c.OTPSecret) < 32:
		return errors.New("OTP secret must contain at least 32 random bytes")
	case c.OTPTTL < time.Minute || c.OTPTTL > 15*time.Minute || c.OTPTTL%time.Minute != 0:
		return errors.New("OTP TTL must be whole minutes between 1 and 15")
	case c.ResendCooldown < time.Second || c.ResendCooldown >= c.OTPTTL || c.ResendCooldown%time.Second != 0:
		return errors.New("resend cooldown must be positive whole seconds below OTP TTL")
	case c.MaxAttempts < 1 || c.MaxAttempts > 10:
		return errors.New("max OTP attempts must be between 1 and 10")
	case c.RateWindow < c.OTPTTL ||
		c.RateWindow > 24*time.Hour ||
		c.MaxRequestsPerEmail < 1 ||
		c.MaxRequestsGlobal < c.MaxRequestsPerEmail ||
		c.MaxFailuresPerEmail < int64(c.MaxAttempts):
		return errors.New("invalid authentication rate limits")
	case c.EmailChangeTTL < 2*c.OTPTTL || c.EmailChangeTTL > time.Hour:
		return errors.New("email change TTL must allow both OTP steps and be at most one hour")
	case c.RefreshTTL <= 0:
		return errors.New("refresh TTL must be positive")
	}
	return nil
}
