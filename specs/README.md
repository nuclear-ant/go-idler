# Technical Specifications

This directory contains technical specifications for go-idler features, following [GitHub's spec-kit](https://github.com/github/spec-kit) approach.

## Specifications

- [001-dynamic-account-management.md](001-dynamic-account-management.md) - Hot reload for account changes via SIGHUP

## Writing Specifications

When adding new specs:

1. **Copy the template**: Start from `_template.md`
2. **Number sequentially**: Use format `NNN-feature-name.md`
3. **Keep concise**: Focus on architecture and key decisions
4. **Link to docs**: Reference existing documentation
5. **Update this README**: Add your spec to the list above

## Spec Lifecycle

```
Draft → Review → Approved → Implemented → Archived
```

- **Draft**: Initial proposal, open for feedback
- **Review**: Under team review
- **Approved**: Accepted for implementation
- **Implemented**: Feature completed
- **Archived**: Superseded by newer spec

## Structure

Each spec should include:
- **Status**: Current lifecycle stage
- **Context**: Why this feature exists
- **Goals**: What we want to achieve
- **Non-Goals**: What we explicitly won't do
- **Design**: Architecture and implementation
- **Alternatives**: Other approaches considered
- **Open Questions**: Unresolved issues
