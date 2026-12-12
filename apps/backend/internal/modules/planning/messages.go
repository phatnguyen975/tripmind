package planning

import (
	"fmt"
	"maps"
	"slices"
)

// Language selects the language of a message. Anything other than English is
// Vietnamese, the default.
type Language string

const (
	// Vietnamese is the default message language.
	Vietnamese Language = "vi"
	// English is the other message language.
	English Language = "en"
)

// MessageNames gives messages the names and places they may mention.
type MessageNames struct {
	// Places and Options name the places and options of the draft.
	Places  map[PlaceID]Names
	Options map[OptionID]Names
	// StopPlaces is the place of each stop.
	StopPlaces map[StopID]PlaceID
	// OptionPlaces is the place each option belongs to.
	OptionPlaces map[OptionID]PlaceID
}

// Messages renders violations and warnings as sentences in one language.
type Messages struct {
	Language Language
	Names    MessageNames
}

// Violation returns the message of a violation in the language of m. It names
// the places and options involved by their names in that language, falling
// back to the Vietnamese name, and never states a cap, an amount over a cap or
// the member who holds a cap. A code the catalog does not know gets a generic
// message, so the message is never empty.
func (m Messages) Violation(v Violation) string {
	if write, ok := violationMessages[v.Code]; ok {
		return write(m, v)
	}
	return m.say("Lịch trình chưa đáp ứng một quy tắc lập kế hoạch.", "The schedule does not meet a planning rule.")
}

// Warning returns the message of a warning in the language of m, under the
// same naming rules as Violation.
func (m Messages) Warning(w Warning) string {
	if write, ok := warningMessages[w.Code]; ok {
		return write(m, w)
	}
	return m.say("Có một điều cần lưu ý về lịch trình này.", "There is something to note about this schedule.")
}

// KnownViolationCodes lists every violation code the contract knows, each with
// a message of its own, in alphabetical order.
func KnownViolationCodes() []ViolationCode {
	return slices.Sorted(maps.Keys(violationMessages))
}

// KnownWarningCodes lists every warning code the contract knows, each with a
// message of its own, in alphabetical order.
func KnownWarningCodes() []WarningCode {
	return slices.Sorted(maps.Keys(warningMessages))
}

// say returns the sentence of the language with its names filled in.
func (m Messages) say(vi, en string, names ...any) string {
	if m.Language == English {
		return fmt.Sprintf(en, names...)
	}
	return fmt.Sprintf(vi, names...)
}

// name picks the name in the language of m, falling back to the Vietnamese
// name. It reports false when no name is known.
func (m Messages) name(n Names) (string, bool) {
	if m.Language == English && n.EN != nil && *n.EN != "" {
		return *n.EN, true
	}
	return n.VI, n.VI != ""
}

func (m Messages) place(id PlaceID, unknown string) string {
	if name, ok := m.name(m.Names.Places[id]); ok {
		return name
	}
	return unknown
}

// stop names the place of a stop.
func (m Messages) stop(id StopID) string {
	return m.place(m.Names.StopPlaces[id], m.say("điểm dừng này", "this stop"))
}

func (m Messages) option(id OptionID) string {
	if name, ok := m.name(m.Names.Options[id]); ok {
		return name
	}
	return m.say("lựa chọn này", "this option")
}

// violationMessages is the catalog of violation codes.
var violationMessages = map[ViolationCode]func(Messages, Violation) string{
	"scheduleEmpty": func(m Messages, _ Violation) string {
		return m.say("Lịch trình chưa có điểm dừng nào. Hãy thêm ít nhất một điểm dừng.", "The schedule has no stops. Add at least one stop.")
	},
	"tripDatePast": func(m Messages, _ Violation) string {
		return m.say("Ngày đầu tiên của chuyến đi đã qua. Hãy chọn từ hôm nay trở đi.", "The first trip date has already passed. Choose today or a later date.")
	},
	"outsideTripDates": func(m Messages, v Violation) string {
		return m.say("Điểm dừng tại %s nằm ở một ngày không còn thuộc chuyến đi.", "The stop at %s is on a date that is no longer part of the trip.", m.stop(v.StopID))
	},
	"outsideDailyWindow": func(m Messages, v Violation) string {
		return m.say("Điểm dừng tại %s nằm ngoài khung giờ của ngày đó.", "The stop at %s is outside the time window of its day.", m.stop(v.StopID))
	},
	"stopOrder": func(m Messages, v Violation) string {
		return m.say("Điểm dừng tại %s bắt đầu trước điểm dừng trước đó. Hãy sắp xếp các điểm dừng theo thứ tự thời gian.",
			"The stop at %s starts before the previous stop. Put the stops in time order.", m.stop(v.StopID))
	},
	"stopOverlap": func(m Messages, v Violation) string {
		return m.say("Điểm dừng tại %s bắt đầu trước khi điểm dừng trước đó kết thúc.",
			"The stop at %s starts before the previous stop ends.", m.stop(v.StopID))
	},
	"placeNotInRelease": func(m Messages, v Violation) string {
		if v.StopID == "" {
			return m.say("Điểm xuất phát không còn trong dữ liệu đã kiểm tra, nên chưa kiểm tra thời gian di chuyển từ đó.",
				"The starting place is no longer in the checked data, so travel time from it was not checked.")
		}
		return m.say("%s không còn trong dữ liệu đã kiểm tra. Hãy chọn địa điểm khác.",
			"%s is no longer in the checked data. Choose another place.", m.stop(v.StopID))
	},
	"optionNotInRelease": func(m Messages, v Violation) string {
		return m.say("%s, được chọn cho điểm dừng tại %s, không còn trong dữ liệu đã kiểm tra.",
			"%s, chosen for the stop at %s, is no longer in the checked data.", m.option(v.OptionID), m.stop(v.StopID))
	},
	"optionWrongPlace": func(m Messages, v Violation) string {
		owner, known := m.Names.OptionPlaces[v.OptionID]
		if !known {
			return m.say("%s không thuộc %s.", "%s does not belong to %s.", m.option(v.OptionID), m.stop(v.StopID))
		}
		return m.say("%s thuộc về %s, không thuộc %s.", "%s belongs to %s, not to %s.",
			m.option(v.OptionID), m.place(owner, m.say("một địa điểm khác", "another place")), m.stop(v.StopID))
	},
	"openingPeriod": func(m Messages, v Violation) string {
		return m.say("%s không mở cửa trong toàn bộ thời gian của điểm dừng này.",
			"%s is not open for the whole time of this stop.", m.stop(v.StopID))
	},
	"holidayClosure": func(m Messages, v Violation) string {
		return m.say("%s đóng cửa vào ngày lễ này.", "%s is closed on this public holiday.", m.stop(v.StopID))
	},
	"travelGap": func(m Messages, v Violation) string {
		return m.say("Không đủ thời gian để đi xe máy đến %s từ nơi trước đó.",
			"There is not enough time to ride to %s from the previous place.", m.stop(v.StopID))
	},
	"rain": func(m Messages, v Violation) string {
		return m.say("Dự báo có khả năng mưa lớn khi đến %s. Hãy đổi giờ hoặc chọn địa điểm trong nhà.",
			"Rain is likely during the stop at %s. Change the time or choose an indoor place.", m.stop(v.StopID))
	},
	"visitChargeUnresolved": func(m Messages, v Violation) string {
		return m.say("Chưa xác định được phí tham quan tại %s. Hãy chọn một lựa chọn đã bao gồm phí tham quan.",
			"The visit charge at %s is not established. Choose an option that covers the visit.", m.stop(v.StopID))
	},
	"optionUnresolved": func(m Messages, v Violation) string {
		return m.say("Chưa tính được chi phí của %s vì dữ liệu chưa nói rõ nó có bao gồm phí tham quan hay không.",
			"The cost of %s cannot be calculated because the checked data does not say whether it covers the visit.", m.option(v.OptionID))
	},
	"multipleVisitOptions": func(m Messages, v Violation) string {
		return m.say("Có nhiều hơn một lựa chọn bao gồm phí tham quan tại %s. Hãy chỉ chọn một.",
			"More than one option covers the visit at %s. Choose only one.", m.stop(v.StopID))
	},
	"agentSelectionRequired": func(m Messages, v Violation) string {
		return m.say("Có người tham gia chưa chọn mục chi phí nào tại %s. Hãy chọn ít nhất một mục cho mỗi người.",
			"A participant has no priced choice at %s. Choose at least one for each participant.", m.stop(v.StopID))
	},
	"agentAdmissionRequired": func(m Messages, v Violation) string {
		return m.say("Phí vào cửa tại %s chưa được chọn. Hãy chọn một mục đã bao gồm phí vào cửa cho mỗi người.",
			"The admission charge at %s is not selected. Choose an option that covers the visit for each participant.", m.stop(v.StopID))
	},
	"individualBudgetExceeded": func(m Messages, _ Violation) string {
		return m.say("Chi phí ước tính vượt quá ngân sách của bạn.", "The estimated spending is over your budget.")
	},
	"groupBudgetExceeded": func(m Messages, _ Violation) string {
		return m.say("Tổng chi phí ước tính vượt quá ngân sách của nhóm.", "The estimated total spending is over the group budget.")
	},
	"participantCapExceeded": func(m Messages, _ Violation) string {
		return m.say("Chi phí ước tính của một người tham gia vượt quá mức giới hạn áp dụng cho chuyến đi này.",
			"A participant's estimated spending is over the limit that applies to this trip.")
	},
	"participantIneligible": func(m Messages, _ Violation) string {
		return m.say("Một người tham gia được chọn không còn là thành viên đủ điều kiện của nhóm.",
			"A selected participant is no longer an eligible member of the group.")
	},
}

// warningMessages is the catalog of warning codes.
var warningMessages = map[WarningCode]func(Messages, Warning) string{
	"holidayHoursUnverified": func(m Messages, w Warning) string {
		return m.say("Giờ mở cửa dịp lễ của %s chưa được xác minh. Đã dùng giờ mở cửa thông thường.",
			"Holiday opening hours are not verified for %s. Regular hours were used.", m.stop(w.StopID))
	},
	"holidayCalendarUnavailable": func(m Messages, _ Warning) string {
		return m.say("Chưa có lịch ngày lễ đã xác minh cho ngày này, nên đã dùng giờ mở cửa thông thường.",
			"No verified holiday calendar covers this date, so regular opening hours were used.")
	},
	"forecastUnavailable": func(m Messages, w Warning) string {
		return m.say("Chưa có dự báo mưa cho điểm dừng tại %s, nên chưa kiểm tra được thời tiết.",
			"No rain forecast is available for the stop at %s, so the weather was not checked.", m.stop(w.StopID))
	},
}
