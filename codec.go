package wllama

import (
	"webtyp.com/fmt"
	"webtyp.com/json"
	"webtyp.com/llm"
	"webtyp.com/model"
)

// --- createSystemOne encoding / decoding ---

type systemOnePayload struct {
	q llm.Question
}

func (p *systemOnePayload) IsNil() bool { return p == nil }

func (p *systemOnePayload) EncodeFields(w model.FieldWriter) {
	w.String("state", p.q.Context)
	w.Object("questions", &systemOneQuestions{q: p.q})
}

type systemOneQuestions struct {
	q llm.Question
}

func (q *systemOneQuestions) IsNil() bool { return q == nil }

func (q *systemOneQuestions) EncodeFields(w model.FieldWriter) {
	w.Object("q", &systemOneChoice{q: q.q})
}

type systemOneChoice struct {
	q llm.Question
}

func (c *systemOneChoice) IsNil() bool { return c == nil }

func (c *systemOneChoice) EncodeFields(w model.FieldWriter) {
	w.String("type", "choice")
	w.String("instructions", c.q.Text)
	w.Object("criteria", &systemOneCriteria{options: c.q.Options})
}

type systemOneCriteria struct {
	options []string
}

func (c *systemOneCriteria) IsNil() bool { return c == nil }

func (c *systemOneCriteria) EncodeFields(w model.FieldWriter) {
	for i, opt := range c.options {
		w.String(fmt.Sprint(i), opt)
	}
}

func encodeSystemOne(q llm.Question) (string, error) {
	var out string
	if err := json.Encode(&systemOnePayload{q: q}, &out); err != nil {
		return "", err
	}
	return out, nil
}

type systemOneResponse struct {
	numOptions int
	gotAnswer  bool
	choiceKey  string
	confidence float64
	probs      []float64
}

func (r *systemOneResponse) IsNil() bool { return r == nil }

func (r *systemOneResponse) DecodeFields(fr model.FieldReader) {
	ans := &systemOneAnswers{parent: r}
	fr.Object("answers", ans)
}

type systemOneAnswers struct {
	parent *systemOneResponse
}

func (a *systemOneAnswers) IsNil() bool { return a == nil }

func (a *systemOneAnswers) DecodeFields(fr model.FieldReader) {
	item := &systemOneAnswerItem{parent: a.parent}
	if fr.Object("q", item) {
		a.parent.gotAnswer = true
	}
}

type systemOneAnswerItem struct {
	parent *systemOneResponse
}

func (a *systemOneAnswerItem) IsNil() bool { return a == nil }

func (a *systemOneAnswerItem) DecodeFields(fr model.FieldReader) {
	if s, ok := fr.String("choice"); ok {
		a.parent.choiceKey = s
	}
	if f, ok := fr.Float("confidence"); ok {
		a.parent.confidence = f
	}
	probs := &systemOneProbs{parent: a.parent}
	fr.Object("probabilities", probs)
}

type systemOneProbs struct {
	parent *systemOneResponse
}

func (p *systemOneProbs) IsNil() bool { return p == nil }

func (p *systemOneProbs) DecodeFields(fr model.FieldReader) {
	for i := 0; i < p.parent.numOptions; i++ {
		if f, ok := fr.Float(fmt.Sprint(i)); ok {
			p.parent.probs[i] = f
		}
	}
}

func decodeSystemOne(raw string, numOptions int) (llm.Decision, error) {
	resp := &systemOneResponse{
		numOptions: numOptions,
		probs:      make([]float64, numOptions),
	}
	if err := json.Decode(raw, resp); err != nil || !resp.gotAnswer {
		return llm.Decision{}, ErrInvalidResponse
	}
	dec := llm.Decision{
		Confidence: resp.confidence,
		Probs:      resp.probs,
	}
	if idx, ok := parseIndex(resp.choiceKey, numOptions); ok {
		dec.Choice = idx
		if dec.Confidence == 0 && dec.Probs[idx] > 0 {
			dec.Confidence = dec.Probs[idx]
		}
		return dec, nil
	}
	bestIdx := 0
	bestProb := dec.Probs[0]
	for i := 1; i < numOptions; i++ {
		if dec.Probs[i] > bestProb {
			bestProb = dec.Probs[i]
			bestIdx = i
		}
	}
	dec.Choice = bestIdx
	dec.Confidence = bestProb
	return dec, nil
}

// --- createChatCompletion encoding / decoding ---

type chatRequestPayload struct {
	req llm.Request
}

func (p *chatRequestPayload) IsNil() bool { return p == nil }

func (p *chatRequestPayload) EncodeFields(w model.FieldWriter) {
	msgCount := len(p.req.Messages)
	if p.req.System != "" {
		msgCount++
	}
	arr := w.Array("messages", msgCount)
	if p.req.System != "" {
		arr.Object(&chatMessagePayload{role: "system", content: p.req.System})
	}
	for _, m := range p.req.Messages {
		arr.Object(&chatMessagePayload{
			role:       string(m.Role),
			content:    m.Content,
			toolCallID: m.ToolCallID,
			toolCalls:  m.ToolCalls,
		})
	}
	arr.Close()

	if len(p.req.Tools) > 0 {
		tarr := w.Array("tools", len(p.req.Tools))
		for _, td := range p.req.Tools {
			tarr.Object(&chatToolPayload{td: td})
		}
		tarr.Close()
	}

	if p.req.ResponseSchema != "" {
		w.Object("response_format", &chatResponseFormat{schema: p.req.ResponseSchema})
	}

	if p.req.MaxOutputTokens > 0 {
		w.Int("max_tokens", int64(p.req.MaxOutputTokens))
	}

	w.Object("chat_template_kwargs", &chatTemplateKwargs{})
}

type chatMessagePayload struct {
	role       string
	content    string
	toolCallID string
	toolCalls  []llm.ToolCall
}

func (m *chatMessagePayload) IsNil() bool { return m == nil }

func (m *chatMessagePayload) EncodeFields(w model.FieldWriter) {
	w.String("role", m.role)
	w.String("content", m.content)
	if m.toolCallID != "" {
		w.String("tool_call_id", m.toolCallID)
	}
	if len(m.toolCalls) > 0 {
		arr := w.Array("tool_calls", len(m.toolCalls))
		for _, tc := range m.toolCalls {
			arr.Object(&chatToolCallPayload{tc: tc})
		}
		arr.Close()
	}
}

type chatToolCallPayload struct {
	tc llm.ToolCall
}

func (t *chatToolCallPayload) IsNil() bool { return t == nil }

func (t *chatToolCallPayload) EncodeFields(w model.FieldWriter) {
	w.String("id", t.tc.ID)
	w.String("type", "function")
	w.Object("function", &chatToolCallFuncPayload{tc: t.tc})
}

type chatToolCallFuncPayload struct {
	tc llm.ToolCall
}

func (f *chatToolCallFuncPayload) IsNil() bool { return f == nil }

func (f *chatToolCallFuncPayload) EncodeFields(w model.FieldWriter) {
	w.String("name", f.tc.Name)
	w.String("arguments", f.tc.Input)
}

type chatToolPayload struct {
	td llm.ToolDef
}

func (t *chatToolPayload) IsNil() bool { return t == nil }

func (t *chatToolPayload) EncodeFields(w model.FieldWriter) {
	w.String("type", "function")
	w.Object("function", &chatToolFuncPayload{td: t.td})
}

type chatToolFuncPayload struct {
	td llm.ToolDef
}

func (f *chatToolFuncPayload) IsNil() bool { return f == nil }

func (f *chatToolFuncPayload) EncodeFields(w model.FieldWriter) {
	w.String("name", f.td.Name)
	w.String("description", f.td.Description)
	if f.td.InputSchema != "" {
		w.Raw("parameters", f.td.InputSchema)
	}
}

type chatResponseFormat struct {
	schema string
}

func (r *chatResponseFormat) IsNil() bool { return r == nil }

func (r *chatResponseFormat) EncodeFields(w model.FieldWriter) {
	w.String("type", "json_schema")
	w.Object("json_schema", &chatJSONSchema{schema: r.schema})
}

type chatJSONSchema struct {
	schema string
}

func (s *chatJSONSchema) IsNil() bool { return s == nil }

func (s *chatJSONSchema) EncodeFields(w model.FieldWriter) {
	w.String("name", "output")
	w.Bool("strict", true)
	w.Raw("schema", s.schema)
}

type chatTemplateKwargs struct{}

func (k *chatTemplateKwargs) IsNil() bool { return k == nil }

func (k *chatTemplateKwargs) EncodeFields(w model.FieldWriter) {
	w.Bool("enable_thinking", false)
}

func encodeChatCompletion(req llm.Request) (string, error) {
	var out string
	if err := json.Encode(&chatRequestPayload{req: req}, &out); err != nil {
		return "", err
	}
	return out, nil
}

type chatResponsePayload struct {
	resp      llm.Response
	gotChoice bool
}

func (r *chatResponsePayload) IsNil() bool { return r == nil }

func (r *chatResponsePayload) DecodeFields(fr model.FieldReader) {
	if arr, ok := fr.Array("choices"); ok && arr.Len() > 0 {
		ch := &chatChoicePayload{parent: r}
		if arr.Object(0, ch) {
			r.gotChoice = true
		}
	}
	u := &chatUsagePayload{parent: r}
	fr.Object("usage", u)
}

type chatChoicePayload struct {
	parent *chatResponsePayload
}

func (c *chatChoicePayload) IsNil() bool { return c == nil }

func (c *chatChoicePayload) DecodeFields(fr model.FieldReader) {
	if reason, ok := fr.String("finish_reason"); ok {
		switch reason {
		case "tool_calls":
			c.parent.resp.StopReason = llm.StopToolUse
		case "length":
			c.parent.resp.StopReason = llm.StopMaxTokens
		default:
			c.parent.resp.StopReason = llm.StopEndTurn
		}
	}
	msg := &chatReplyMsgPayload{parent: c.parent}
	fr.Object("message", msg)
}

type chatReplyMsgPayload struct {
	parent *chatResponsePayload
}

func (m *chatReplyMsgPayload) IsNil() bool { return m == nil }

func (m *chatReplyMsgPayload) DecodeFields(fr model.FieldReader) {
	if text, ok := fr.String("content"); ok {
		m.parent.resp.Text = text
	}
	if arr, ok := fr.Array("tool_calls"); ok {
		for i := 0; i < arr.Len(); i++ {
			tc := &chatReplyToolCall{}
			if arr.Object(i, tc) {
				m.parent.resp.ToolCalls = append(m.parent.resp.ToolCalls, tc.tc)
			}
		}
	}
}

type chatReplyToolCall struct {
	tc llm.ToolCall
}

func (t *chatReplyToolCall) IsNil() bool { return t == nil }

func (t *chatReplyToolCall) DecodeFields(fr model.FieldReader) {
	if id, ok := fr.String("id"); ok {
		t.tc.ID = id
	}
	fn := &chatReplyToolCallFunc{tc: &t.tc}
	fr.Object("function", fn)
}

type chatReplyToolCallFunc struct {
	tc *llm.ToolCall
}

func (f *chatReplyToolCallFunc) IsNil() bool { return f == nil }

func (f *chatReplyToolCallFunc) DecodeFields(fr model.FieldReader) {
	if name, ok := fr.String("name"); ok {
		f.tc.Name = name
	}
	if args, ok := fr.String("arguments"); ok {
		f.tc.Input = args
	}
}

type chatUsagePayload struct {
	parent *chatResponsePayload
}

func (u *chatUsagePayload) IsNil() bool { return u == nil }

func (u *chatUsagePayload) DecodeFields(fr model.FieldReader) {
	if n, ok := fr.Int("prompt_tokens"); ok {
		u.parent.resp.Usage.InputTokens = int(n)
	}
	if n, ok := fr.Int("completion_tokens"); ok {
		u.parent.resp.Usage.OutputTokens = int(n)
	}
}

func decodeChatCompletion(raw string) (llm.Response, error) {
	p := &chatResponsePayload{
		resp: llm.Response{StopReason: llm.StopEndTurn},
	}
	if err := json.Decode(raw, p); err != nil || !p.gotChoice {
		return llm.Response{}, ErrInvalidResponse
	}
	if len(p.resp.ToolCalls) > 0 {
		p.resp.StopReason = llm.StopToolUse
	}
	return p.resp, nil
}

func parseIndex(raw string, limit int) (int, bool) {
	v, err := fmt.Convert(fmt.TrimSpace(raw)).Int()
	if err != nil || v < 0 || v >= limit {
		return 0, false
	}
	return v, true
}
