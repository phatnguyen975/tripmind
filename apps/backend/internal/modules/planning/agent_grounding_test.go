package planning

import (
	"encoding/json"
	"testing"

	"golang.org/x/text/unicode/norm"
)

// groundsP04 judges rationales for p04, an outdoor place of proposalRelease,
// against the given retrieved facts.
func groundsP04(retrieved AgentRetrievedFacts) func(string) bool {
	grounds := agentGrounds{release: proposalRelease(), retrieved: map[string]AgentRetrievedFacts{"p04": retrieved}}
	return func(rationale string) bool { return grounds.grounded("p04", rationale) }
}

func TestAgentGroundingReadsVietnameseMagnitudeWords(t *testing.T) {
	tests := []struct {
		rationale string
		amount    int64
		want      bool
	}{
		{"Vé 70 nghìn đồng hợp túi tiền.", 70_000, true},
		{"Vé chỉ 70 ngàn.", 70_000, true},
		{"Vé chỉ 70nghìn.", 70_000, true},
		{"Vé chỉ 70k.", 70_000, true},
		{"Vé 2 triệu đồng.", 2_000_000, true},
		{"Vé 2tr mỗi người.", 2_000_000, true},
		{"Vé 70 nghìn tối đa.", 70_000, true},
		{"Vé vào cửa chỉ 2 triệu đồng.", 2, false},
		{"Có hơn 2 nghìn lượt đánh giá tốt.", 2, false},
		{"Vé 2 tr mỗi người.", 2, false},
		// A longer word that starts like a magnitude is not one.
		{"Cả 2 trong số đó đều đẹp.", 2, true},
	}
	for _, test := range tests {
		t.Run(test.rationale, func(t *testing.T) {
			grounded := groundsP04(AgentRetrievedFacts{Amounts: []int64{test.amount}})
			if got := grounded(test.rationale); got != test.want {
				t.Errorf("grounded = %t, want %t with %d retrieved", got, test.want, test.amount)
			}
		})
	}
}

func TestAgentGroundingDoesNotCountThePriceLevel(t *testing.T) {
	facts := newAgentProposalFacts(nil)
	err := facts.add([]AgentToolReply{{Name: "search_places",
		Content: json.RawMessage(`{"candidates":[{"place":"p04","priceLevel":2}]}`)}})
	if err != nil {
		t.Fatal(err)
	}
	grounds := agentGrounds{release: proposalRelease(), retrieved: facts.retrieved}
	if grounds.grounded("p04", "Có 2 khu trưng bày.") {
		t.Error("the price level grounded a count")
	}
}

func TestAgentGroundingReadsNoonHours(t *testing.T) {
	tests := []struct {
		rationale string
		clock     int
		want      bool
	}{
		{"Đóng cửa lúc 11 giờ trưa.", 11 * 60, true},
		{"Đóng cửa lúc 11 giờ trưa.", 23 * 60, false},
		{"Mở cửa đến 10h trưa.", 10 * 60, true},
		{"Đóng cửa lúc 12 giờ trưa.", 12 * 60, true},
		{"Đóng cửa lúc 1 giờ trưa.", 13 * 60, true},
		{"Đóng cửa lúc 2 giờ trưa.", 14 * 60, true},
	}
	for _, test := range tests {
		t.Run(test.rationale, func(t *testing.T) {
			grounded := groundsP04(AgentRetrievedFacts{Clocks: []int{test.clock}})
			if got := grounded(test.rationale); got != test.want {
				t.Errorf("grounded = %t, want %t with minute %d retrieved", got, test.want, test.clock)
			}
		})
	}
}

func TestAgentGroundingReadsDecomposedText(t *testing.T) {
	// 5 is retrieved, so only the name of p05 can reject the sentence below.
	grounded := groundsP04(AgentRetrievedFacts{Clocks: []int{480}, Amounts: []int64{5}})
	for _, rationale := range []string{"Gần Điểm p05 nên dễ kết hợp.", "Một không gian trong nhà mát mẻ."} {
		if grounded(norm.NFD.String(rationale)) {
			t.Errorf("decomposed %q was accepted", rationale)
		}
	}
	if !grounded(norm.NFD.String("Mở cửa từ 8 giờ sáng.")) {
		t.Error("a decomposed checked time was rejected")
	}

	release := proposalRelease()
	release[4].Facts.NameVI = norm.NFD.String(release[4].Facts.NameVI)
	grounds := agentGrounds{release: release,
		retrieved: map[string]AgentRetrievedFacts{"p04": {Amounts: []int64{5}}}}
	if grounds.grounded("p04", "Gần Điểm p05 nên dễ kết hợp.") {
		t.Error("a place with a decomposed name was not recognised")
	}
}

func TestAgentGroundingEndsASentenceWithoutASpace(t *testing.T) {
	tests := []struct {
		rationale string
		want      bool
	}{
		{"Mở cửa từ 08:00.Giá rẻ.", false},
		{"Cảnh đẹp!Vé 50.000 đồng.", false},
		{"Gọi là “vườn xanh”.Ở đây yên tĩnh.", false},
		{"Vé 50.000 đồng.", true},
		{"Mở cửa lúc 8 A.M. mỗi ngày.", true},
		{"Nằm ở TP.HCM, mở cửa lúc 08:00.", true},
		{"Nằm ở Q.Bình Thạnh, mở cửa lúc 08:00.", true},
	}
	grounded := groundsP04(AgentRetrievedFacts{Clocks: []int{480}, Amounts: []int64{50_000}})
	for _, test := range tests {
		t.Run(test.rationale, func(t *testing.T) {
			if got := grounded(test.rationale); got != test.want {
				t.Errorf("grounded = %t, want %t", got, test.want)
			}
		})
	}
}
