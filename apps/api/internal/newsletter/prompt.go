package newsletter

import _ "embed"

// AssessmentPrompt and ResponseSchema are frozen offline evaluation artifacts.
// They do not establish model quality or grant provider execution authority.
//
//go:embed ranking-prompt.txt
var AssessmentPrompt string

//go:embed ranking-response.schema.json
var ResponseSchema string
