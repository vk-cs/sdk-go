# Contributing to VK Cloud Go SDK

We welcome bug reports, feature requests, documentation improvements, and code contributions through [GitHub Issues](https://github.com/vk-cs/sdk-go/issues) and [pull requests](https://github.com/vk-cs/sdk-go/pulls).

## How contributions are handled

Cloud API maintains the SDK in an internal repository, where development, integration, and testing take place. Updates are then published to this GitHub repository as part of SDK releases. We review external pull requests, but do not merge them directly on GitHub.

After discussion and review, we close each pull request with one of these outcomes:

- **Accepted:** we transfer the accepted change to our internal development process. The closing comment confirms that it will be included in upcoming releases and that the contributor will be credited as a co-author. We do not name or promise a particular release version or date.
- **Declined:** the closing comment explains why we are not accepting the proposal.

Closing an accepted pull request does not mean that the change has already been released. The closing comment is the final update on that pull request; we do not post a follow-up there after publication. See [releases](https://github.com/vk-cs/sdk-go/releases) for published SDK updates.

For accepted contributions, we preserve attribution through a `Co-authored-by` trailer in the public commit that carries the change, including when several internal changes are published as one commit. We retain a reference to the original pull request so the contribution can be traced back to its author. Your contribution's commit identity is used for attribution; a GitHub-provided `noreply` email address is suitable if you prefer not to publish a personal address.

Issues remain a place to report problems, propose improvements, and discuss solutions. The pull request closure process above does not mean that all related issues are automatically closed.

## Before opening an issue

- Search existing open and closed issues and pull requests for the same topic.
- Choose the bug report, feature request, or documentation form.
- Include the SDK version you are using.
- Remove credentials, tokens, authorization headers, personal data, and confidential project information from code, logs, screenshots, and attachments.

### Bug reports

Describe the expected and actual behavior, provide a minimal reproducible example, and list the affected service or operation, SDK version, and operating system. Include the last working version if this is a regression. If possible, check whether the problem also occurs with the latest SDK version and report the result.

Sanitized error messages and an API `trace_id`, when available and safe to share, help us investigate. Do not include unredacted HTTP request or response dumps.

### Feature requests

Explain the problem or use case, the behavior you need, and any alternatives or workarounds you have considered. An example of the proposed API is helpful. Let us know if you would like to contribute an implementation.

For substantial changes, open an issue to discuss the approach before investing time in a pull request.

### Documentation improvements

Link to the affected page, file, or example. Explain what is incorrect or unclear and suggest the intended wording or behavior. Small documentation fixes can also be submitted directly as a pull request.

## Submitting a pull request

1. Fork the public repository and create a branch from its default branch.
2. Keep the change focused and link any related issue using `Related to #...`. Avoid automatic issue-closing keywords: closing or internally accepting a pull request does not establish that a fix is publicly available.
3. Where possible, include the results of available checks. The team performs internal checks.
4. Complete the pull request template, including the acknowledgement of the review, transfer, and closure process above.

### Generated code

Files marked `Code generated ... DO NOT EDIT`, including generated service and aggregator code, are overwritten by generation. We do not accept direct edits to these files. Open an issue with a reproduction or the desired API behavior instead; maintainers will address the underlying specification or generator internally.

Changes to handwritten SDK code and documentation are welcome through pull requests.

## License

The SDK is distributed under the [Apache License 2.0](LICENSE). Contributions are provided under the same license. Submit only material that you have the right to contribute.
