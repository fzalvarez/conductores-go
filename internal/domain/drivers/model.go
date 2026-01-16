package drivers

type AvailabilityStatus string

const (
	AvailabilityAvailable   AvailabilityStatus = "available"
	AvailabilityNotLooking  AvailabilityStatus = "not_looking"
	AvailabilityOpenToOffer AvailabilityStatus = "open_to_offers"
)

type Driver struct {
	ID        string
	IAMUserID string

	FirstName    string
	AgeYears     int
	Sex          *string
	Nationality  *string
	Availability AvailabilityStatus
	StarsScore   float64
}
