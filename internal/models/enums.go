package models

type CameraType string

const (
	CameraTypeRaySharp CameraType = "raysharp"
	CameraTypeDahua    CameraType = "dahua"
)

type DetectionType string

const (
	DetectionTypeMotion DetectionType = "Motion"
	DetectionTypePerson DetectionType = "Person"
)

var AllDetectionTypes = []DetectionType{
	DetectionTypeMotion,
	DetectionTypePerson,
}

type CrossType string

const (
	CrossTypeIn  CrossType = "Cross In"
	CrossTypeOut CrossType = "Cross Out"
)

var AllCrossTypes = []CrossType{
	CrossTypeIn,
	CrossTypeOut,
}

func (d DetectionType) IsValid() bool {
	switch d {
	case DetectionTypeMotion, DetectionTypePerson:
		return true
	default:
		return false
	}
}

func (c CrossType) IsValid() bool {
	switch c {
	case CrossTypeIn, CrossTypeOut:
		return true
	default:
		return false
	}
}
