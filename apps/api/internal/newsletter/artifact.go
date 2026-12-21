package newsletter

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
)

// ReadAssessments loads a bounded local JSON array of complete AI responses,
// each validated against its exact batch. It does not call an AI or certify the
// artifact's provenance; this is an operator's offline evaluation tool.
func ReadAssessments(reader io.Reader, requests []Request) (Assessor, error) {
	if reader == nil || len(requests) > (MaxCandidates+BatchSize-1)/BatchSize {
		return nil, ErrInvalid
	}
	limit := MaxResponseBytes*((MaxCandidates+BatchSize-1)/BatchSize) + 4096
	body, err := io.ReadAll(io.LimitReader(reader, int64(limit)+1))
	if err != nil || len(body) > limit {
		return nil, ErrAssessment
	}
	var raw []json.RawMessage
	if json.Unmarshal(body, &raw) != nil || raw == nil || len(raw) != len(requests) {
		return nil, ErrAssessment
	}
	responses := map[string]Response{}
	for i, request := range requests {
		response, err := Decode(bytes.NewReader(raw[i]), request)
		if err != nil {
			return nil, err
		}
		responses[request.InputID] = response
	}
	return artifactAssessor(responses), nil
}

type artifactAssessor map[string]Response

func (a artifactAssessor) AssessNewsletter(ctx context.Context, r Request) (Response, error) {
	if err := ctx.Err(); err != nil {
		return Response{}, err
	}
	response, ok := a[r.InputID]
	if !ok {
		return Response{}, ErrStale
	}
	return response, nil
}
