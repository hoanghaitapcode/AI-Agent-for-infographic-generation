package promptpipeline

import (
	"errors"
	"testing"
)

func sampleDesign() (Input, Design) {
	const fact = "Có 1.200,5 kg giấy, tăng 25% so với năm 2025."
	return Input{Locale: "vi", Prompt: fact + " Dùng màu xanh, tỉ lệ 16:9."}, Design{
		Analysis: Analysis{
			Topic: "Tái chế", ContentType: "statistics", Complexity: "low", Audience: "Học sinh",
			SourceLanguage: "vi", OutputLanguage: "vi", LearningObjectives: []string{"Nhận biết lượng giấy."},
			PreservedFacts: []string{fact},
		},
		StructuredContent: StructuredContent{
			Title: "Tái chế", Language: "vi", TextMode: "standard", DesignInstructions: []string{"Dùng màu xanh, tỉ lệ 16:9."},
			Sections: []Section{{ID: "paper", Heading: "Giấy", Content: fact, VisualDescription: "Chồng giấy cạnh biểu đồ", TextLabels: []string{"1.200,5 kg", "25%"}, Dialogues: []string{}, PreservedFacts: []string{fact}}},
		},
	}
}

func TestSourceAndTextContract(t *testing.T) {
	in, d := sampleDesign()
	if err := validateContent(in, d); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name    string
		corrupt func(*Input, *Design)
	}{
		{"unknown language", func(_ *Input, d *Design) { d.StructuredContent.Language = "ko" }},
		{"language override", func(in *Input, _ *Design) { in.OutputLanguage = "en" }},
		{"invented quantity", func(_ *Input, d *Design) { d.StructuredContent.Sections[0].TextLabels = []string{"5%"} }},
		{"rounded quantity", func(_ *Input, d *Design) { d.StructuredContent.Sections[0].Content = "Có 1.200 kg giấy" }},
		{"missing fact", func(_ *Input, d *Design) {
			d.Analysis.PreservedFacts = []string{}
			d.StructuredContent.Sections[0].PreservedFacts = []string{}
		}},
		{"missing number even without a label", func(in *Input, _ *Design) { in.Prompt += " Còn 300 hộ chưa tham gia." }},
		{"extra fact", func(_ *Input, d *Design) { d.Analysis.PreservedFacts = append(d.Analysis.PreservedFacts, "new") }},
		{"source substring is not a quantity", func(_ *Input, d *Design) {
			d.Analysis.PreservedFacts = append(d.Analysis.PreservedFacts, "5%")
			d.StructuredContent.Sections[0].PreservedFacts = d.Analysis.PreservedFacts
		}},
		{"unassigned fact", func(_ *Input, d *Design) { d.StructuredContent.Sections[0].PreservedFacts = []string{} }},
		{"foreign art direction", func(_ *Input, d *Design) { d.StructuredContent.DesignInstructions = []string{"Dùng màu đỏ"} }},
		{"credential in output", func(_ *Input, d *Design) { d.StructuredContent.Sections[0].VisualDescription = "api-key: sensitive" }},
		{"credential in section id", func(_ *Input, d *Design) { d.StructuredContent.Sections[0].ID = "sk-not-a-real-secret-123" }},
		{"duplicate ids", func(_ *Input, d *Design) {
			d.StructuredContent.Sections = append(d.StructuredContent.Sections, d.StructuredContent.Sections[0])
		}},
		{"missing sections", func(_ *Input, d *Design) { d.StructuredContent.Sections = nil }},
		{"invalid mode", func(_ *Input, d *Design) { d.StructuredContent.TextMode = "invent" }},
		{"accidental no-text", func(_ *Input, d *Design) { stripLabels(d) }},
		{"visible words forbidden", func(in *Input, _ *Design) { in.Prompt += " Không có chữ." }},
	} {
		t.Run(test.name, func(t *testing.T) {
			in, d := sampleDesign()
			test.corrupt(&in, &d)
			if err := validateContent(in, d); !errors.Is(err, ErrInvalidDesign) {
				t.Fatalf("invalid design accepted: %v", err)
			}
		})
	}
}

func stripLabels(d *Design) {
	c := &d.StructuredContent
	c.Title, c.TextMode = "", "none"
	c.Sections[0].Heading = ""
	c.Sections[0].TextLabels = []string{}
}

func TestExplicitLanguageAndTextModes(t *testing.T) {
	in, d := sampleDesign()
	in.Locale = "en"
	in.Prompt = "Display the results in Vietnamese. " + in.Prompt
	d.Analysis.SourceLanguage = "en"
	if err := validateContent(in, d); err != nil {
		t.Fatal("UI and artwork languages may differ", err)
	}
	d.StructuredContent.Language = "en"
	d.Analysis.OutputLanguage = "en"
	if validateContent(in, d) == nil {
		t.Fatal("ignored requested output language")
	}
	for _, brief := range []string{" Không hiển thị chữ.", " No text.", " Without any text."} {
		in, d := sampleDesign()
		in.Prompt += brief
		stripLabels(&d)
		if err := validateContent(in, d); err != nil {
			t.Fatalf("no text: %v", err)
		}
		d.StructuredContent.Sections[0].Dialogues = []string{"Hi"}
		if validateContent(in, d) == nil {
			t.Fatal("dialogue survived no text")
		}
	}
	in, d = sampleDesign()
	d.StructuredContent.TextMode = "minimal"
	if err := validateContent(in, d); err != nil {
		t.Fatal(err)
	}
	d.StructuredContent.Sections[0].TextLabels = []string{"a", "b", "c", "d"}
	if validateContent(in, d) == nil {
		t.Fatal("too many minimal labels")
	}
}

func TestNumericLabelsMustBeSupportedByTheirOwnSection(t *testing.T) {
	in, d := sampleDesign()
	const other = "Dùng lại 420 kg bìa."
	in.Prompt += " " + other
	d.Analysis.PreservedFacts = append(d.Analysis.PreservedFacts, other)
	d.StructuredContent.Sections = append(d.StructuredContent.Sections, Section{
		ID: "cardboard", Heading: "Bìa", Content: other, VisualDescription: "Hộp bìa",
		TextLabels: []string{"420 kg"}, Dialogues: []string{}, PreservedFacts: []string{other},
	})
	if err := validateContent(in, d); err != nil {
		t.Fatal(err)
	}
	sections := d.StructuredContent.Sections
	sections[0].TextLabels[0], sections[1].TextLabels[0] = sections[1].TextLabels[0], sections[0].TextLabels[0]
	if err := validateContent(in, d); !errors.Is(err, ErrInvalidDesign) {
		t.Fatal("quantities swapped between sections")
	}
}
