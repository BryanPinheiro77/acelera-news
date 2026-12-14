package trustedevidence

import "github.com/BryanPinheiro77/acelera-news/apps/api/internal/verification"

const (
	primary   = verification.TierPrimary
	authority = verification.TierSecurityAuthority
	research  = verification.TierResearch
	outlet    = verification.TierTrustedOutlet
)

// entries is the initial reviewed list. Add entries through reviewed changes
// only; a domain outside this list never counts as support. Primary entries are
// official channels of the named subject, not every page on a shared host.
var entries = []Entry{
	// Security authorities.
	{Host: "cisa.gov", Tier: authority},
	{Host: "nvd.nist.gov", Tier: authority},
	{Host: "cve.org", Tier: authority},
	{Host: "cert.br", Tier: authority},
	{Host: "github.com", PathPrefix: "/advisories/", Tier: authority},

	// Research venues and archives.
	{Host: "arxiv.org", Tier: research},
	{Host: "dl.acm.org", Tier: research},
	{Host: "ieeexplore.ieee.org", Tier: research},
	{Host: "openreview.net", Tier: research},
	{Host: "aclanthology.org", Tier: research},
	{Host: "usenix.org", Tier: research},
	{Host: "proceedings.neurips.cc", Tier: research},
	{Host: "proceedings.mlr.press", Tier: research},
	{Host: "nature.com", Tier: research},
	{Host: "science.org", Tier: research},

	// Established technology and news outlets.
	{Host: "infoq.com", Tier: outlet},
	{Host: "arstechnica.com", Tier: outlet},
	{Host: "theverge.com", Tier: outlet},
	{Host: "techcrunch.com", Tier: outlet},
	{Host: "wired.com", Tier: outlet},
	{Host: "theregister.com", Tier: outlet},
	{Host: "zdnet.com", Tier: outlet},
	{Host: "venturebeat.com", Tier: outlet},
	{Host: "technologyreview.com", Tier: outlet},
	{Host: "spectrum.ieee.org", Tier: outlet},
	{Host: "lwn.net", Tier: outlet},
	{Host: "thenewstack.io", Tier: outlet},
	{Host: "bleepingcomputer.com", Tier: outlet},
	{Host: "securityweek.com", Tier: outlet},
	{Host: "therecord.media", Tier: outlet},
	{Host: "reuters.com", Tier: outlet},
	{Host: "apnews.com", Tier: outlet},
	{Host: "bloomberg.com", Tier: outlet},
	{Host: "tecnoblog.net", Tier: outlet},
	{Host: "canaltech.com.br", Tier: outlet},
	{Host: "olhardigital.com.br", Tier: outlet},

	// Primary sources: official channels of projects and companies.
	{Host: "go.dev", Tier: primary, Subject: "Go", Aliases: []string{"Golang"}},
	{Host: "golang.org", Tier: primary, Subject: "Go", Aliases: []string{"Golang"}},
	{Host: "github.com", PathPrefix: "/golang/", Tier: primary, Subject: "Go", Aliases: []string{"Golang"}},
	{Host: "postgresql.org", Tier: primary, Subject: "PostgreSQL", Aliases: []string{"Postgres"}},
	{Host: "kubernetes.io", Tier: primary, Subject: "Kubernetes", Aliases: []string{"K8s"}},
	{Host: "github.com", PathPrefix: "/kubernetes/", Tier: primary, Subject: "Kubernetes", Aliases: []string{"K8s"}},
	{Host: "python.org", Tier: primary, Subject: "Python"},
	{Host: "rust-lang.org", Tier: primary, Subject: "Rust"},
	{Host: "nodejs.org", Tier: primary, Subject: "Node.js", Aliases: []string{"Node"}},
	{Host: "typescriptlang.org", Tier: primary, Subject: "TypeScript"},
	{Host: "react.dev", Tier: primary, Subject: "React"},
	{Host: "nextjs.org", Tier: primary, Subject: "Next.js"},
	{Host: "kotlinlang.org", Tier: primary, Subject: "Kotlin"},
	{Host: "swift.org", Tier: primary, Subject: "Swift"},
	{Host: "openjdk.org", Tier: primary, Subject: "OpenJDK", Aliases: []string{"Java"}},
	{Host: "kernel.org", Tier: primary, Subject: "Linux", Aliases: []string{"Linux kernel"}},
	{Host: "apache.org", Tier: primary, Subject: "Apache Software Foundation", Aliases: []string{"Apache"}},
	{Host: "cncf.io", Tier: primary, Subject: "CNCF", Aliases: []string{"Cloud Native Computing Foundation"}},
	{Host: "linuxfoundation.org", Tier: primary, Subject: "Linux Foundation"},
	{Host: "mozilla.org", Tier: primary, Subject: "Mozilla", Aliases: []string{"Firefox"}},
	{Host: "openai.com", Tier: primary, Subject: "OpenAI", Aliases: []string{"ChatGPT"}},
	{Host: "anthropic.com", Tier: primary, Subject: "Anthropic", Aliases: []string{"Claude"}},
	{Host: "deepmind.google", Tier: primary, Subject: "Google DeepMind", Aliases: []string{"DeepMind"}},
	{Host: "blog.google", Tier: primary, Subject: "Google"},
	{Host: "developers.googleblog.com", Tier: primary, Subject: "Google"},
	{Host: "cloud.google.com", Tier: primary, Subject: "Google Cloud", Aliases: []string{"Google"}},
	{Host: "ai.google.dev", Tier: primary, Subject: "Google", Aliases: []string{"Gemini"}},
	{Host: "microsoft.com", Tier: primary, Subject: "Microsoft", Aliases: []string{"Azure"}},
	{Host: "github.blog", Tier: primary, Subject: "GitHub", Aliases: []string{"GitHub Copilot", "Copilot"}},
	{Host: "apple.com", Tier: primary, Subject: "Apple"},
	{Host: "about.fb.com", Tier: primary, Subject: "Meta"},
	{Host: "ai.meta.com", Tier: primary, Subject: "Meta", Aliases: []string{"Llama"}},
	{Host: "engineering.fb.com", Tier: primary, Subject: "Meta"},
	{Host: "aws.amazon.com", Tier: primary, Subject: "AWS", Aliases: []string{"Amazon Web Services"}},
	{Host: "nvidia.com", Tier: primary, Subject: "NVIDIA", Aliases: []string{"Nvidia"}},
	{Host: "intel.com", Tier: primary, Subject: "Intel"},
	{Host: "amd.com", Tier: primary, Subject: "AMD"},
	{Host: "deepseek.com", Tier: primary, Subject: "DeepSeek"},
	{Host: "mistral.ai", Tier: primary, Subject: "Mistral AI", Aliases: []string{"Mistral"}},
	{Host: "huggingface.co", PathPrefix: "/blog/", Tier: primary, Subject: "Hugging Face"},
	{Host: "cloudflare.com", Tier: primary, Subject: "Cloudflare"},
	{Host: "docker.com", Tier: primary, Subject: "Docker"},
	{Host: "hashicorp.com", Tier: primary, Subject: "HashiCorp", Aliases: []string{"Terraform"}},
	{Host: "jetbrains.com", Tier: primary, Subject: "JetBrains"},
	{Host: "redhat.com", Tier: primary, Subject: "Red Hat"},
	{Host: "ubuntu.com", Tier: primary, Subject: "Canonical", Aliases: []string{"Ubuntu"}},
	{Host: "oracle.com", Tier: primary, Subject: "Oracle"},
	{Host: "vercel.com", Tier: primary, Subject: "Vercel"},
}
