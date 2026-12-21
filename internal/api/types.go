package api

// ListEnvelope mirrors Wingmint's cursor-paginated list response (§5, §7).
type ListEnvelope[T any] struct {
	Object     string  `json:"object"`
	URL        string  `json:"url"`
	Data       []T     `json:"data"`
	HasMore    bool    `json:"has_more"`
	NextCursor *string `json:"next_cursor"`
}

// Money represents minor-unit currency amounts (§5).
type Money struct {
	Amount   int    `json:"amount"`
	Currency string `json:"currency"`
}

// Club represents GET /api/v1/club.
type Club struct {
	Object      string   `json:"object"`
	ID          string   `json:"id"`
	Slug        string   `json:"slug"`
	Name        string   `json:"name"`
	Timezone    string   `json:"timezone"`
	HomeAirport *string  `json:"home_airport"`
	Auth        ClubAuth `json:"auth"`
}

// ClubAuth describes the authenticated API key's effective identity.
type ClubAuth struct {
	KeyType  string  `json:"key_type"`
	Role     string  `json:"role"`
	Scope    string  `json:"scope"`
	MemberID *string `json:"member_id"`
	UserID   *string `json:"user_id"`
}

// Aircraft represents /api/v1/aircraft items.
type Aircraft struct {
	Object                string   `json:"object"`
	ID                    string   `json:"id"`
	TailNumber            string   `json:"tail_number"`
	Make                  string   `json:"make"`
	Model                 string   `json:"model"`
	Year                  *int     `json:"year"`
	Status                string   `json:"status"`
	ColorKey              string   `json:"color_key"`
	HobbsHours            *float64 `json:"hobbs_hours"`
	TachHours             *float64 `json:"tach_hours"`
	MeterAsOf             *string  `json:"meter_as_of"`
	BillOn                string   `json:"bill_on"`
	HobbsStatus           string   `json:"hobbs_status"`
	TachStatus            string   `json:"tach_status"`
	RatePerHour           Money    `json:"rate_per_hour"`
	PhotoURL              *string  `json:"photo_url"`
	Equipment             *string  `json:"equipment"`
	RegistrationExpiresOn *string  `json:"registration_expires_on"`
	InsuranceExpiresOn    *string  `json:"insurance_expires_on"`
	CreatedAt             string   `json:"created_at"`
	UpdatedAt             string   `json:"updated_at"`
}

// Member represents /api/v1/members items.
type Member struct {
	Object          string  `json:"object"`
	ID              string  `json:"id"`
	UserID          string  `json:"user_id"`
	Name            string  `json:"name"`
	Email           string  `json:"email"`
	Role            string  `json:"role"`
	Status          string  `json:"status"`
	StatusReason    *string `json:"status_reason"`
	StatusChangedAt *string `json:"status_changed_at"`
	IsInstructor    bool    `json:"is_instructor"`
	CreatedAt       string  `json:"created_at"`
}

// Reservation represents /api/v1/reservations items.
type Reservation struct {
	Object              string  `json:"object"`
	ID                  string  `json:"id"`
	Status              string  `json:"status"`
	AircraftID          string  `json:"aircraft_id"`
	MemberID            string  `json:"member_id"`
	InstructorMemberID  *string `json:"instructor_member_id"`
	StartAt             string  `json:"start_at"`
	EndAt               string  `json:"end_at"`
	Purpose             string  `json:"purpose"`
	Notes               *string `json:"notes"`
	CancelledAt         *string `json:"cancelled_at"`
	CancelledByMemberID *string `json:"cancelled_by_member_id"`
	CancelReason        *string `json:"cancel_reason"`
	CreatedAt           string  `json:"created_at"`
	UpdatedAt           string  `json:"updated_at"`
}

// ReservationPreview represents ?dry_run=true responses on reservation writes.
type ReservationPreview struct {
	Object             string  `json:"object"`
	DryRun             bool    `json:"dry_run"`
	OK                 bool    `json:"ok"`
	ID                 string  `json:"id,omitempty"`
	AircraftID         string  `json:"aircraft_id,omitempty"`
	MemberID           string  `json:"member_id,omitempty"`
	InstructorMemberID *string `json:"instructor_member_id,omitempty"`
	StartAt            string  `json:"start_at,omitempty"`
	EndAt              string  `json:"end_at,omitempty"`
	Purpose            string  `json:"purpose,omitempty"`
}

// Flight represents /api/v1/flights items.
type Flight struct {
	Object              string   `json:"object"`
	ID                  string   `json:"id"`
	ReservationID       *string  `json:"reservation_id"`
	AircraftID          string   `json:"aircraft_id"`
	PilotMemberID       *string  `json:"pilot_member_id"`
	LoggedForMemberID   *string  `json:"logged_for_member_id"`
	FlightDate          string   `json:"flight_date"`
	HobbsOut            *float64 `json:"hobbs_out"`
	HobbsIn             *float64 `json:"hobbs_in"`
	TachOut             *float64 `json:"tach_out"`
	TachIn              *float64 `json:"tach_in"`
	BillableHours       *float64 `json:"billable_hours"`
	DeviationResolvedAt *string  `json:"deviation_resolved_at"`
	BilledAmount        *Money   `json:"billed_amount"`
	BilledAt            *string  `json:"billed_at"`
	CreatedAt           string   `json:"created_at"`
	UpdatedAt           string   `json:"updated_at"`
}

// Inspection represents /api/v1/maintenance/inspections items.
type Inspection struct {
	Object           string   `json:"object"`
	ID               string   `json:"id"`
	AircraftID       string   `json:"aircraft_id"`
	Type             string   `json:"type"`
	Title            string   `json:"title"`
	IntervalMonths   *int     `json:"interval_months"`
	IntervalHours    *float64 `json:"interval_hours"`
	DrivesOn         string   `json:"drives_on"`
	LastCompletedOn  *string  `json:"last_completed_on"`
	LastCompletedTis *float64 `json:"last_completed_tis"`
	NextDueOn        *string  `json:"next_due_on"`
	NextDueTis       *float64 `json:"next_due_tis"`
	Active           bool     `json:"active"`
	CreatedAt        string   `json:"created_at"`
	UpdatedAt        string   `json:"updated_at"`
}

// Squawk represents /api/v1/maintenance/squawks items.
type Squawk struct {
	Object             string  `json:"object"`
	ID                 string  `json:"id"`
	AircraftID         string  `json:"aircraft_id"`
	Origin             string  `json:"origin"`
	ReportedByMemberID *string `json:"reported_by_member_id"`
	ReportedByName     string  `json:"reported_by_name"`
	ReportedAt         string  `json:"reported_at"`
	Title              string  `json:"title"`
	Description        *string `json:"description"`
	PhotoURL           *string `json:"photo_url"`
	Hazardous          bool    `json:"hazardous"`
	Status             string  `json:"status"`
	ResolvedByMemberID *string `json:"resolved_by_member_id"`
	ResolvedAt         *string `json:"resolved_at"`
	ResolutionNotes    *string `json:"resolution_notes"`
	CreatedAt          string  `json:"created_at"`
	UpdatedAt          string  `json:"updated_at"`
}
