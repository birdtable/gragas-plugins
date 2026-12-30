// Placed by the gragas commitlint plugin: it prints commitlint 21's report object as JSON, and does nothing else.
export default function format(report) {
	return JSON.stringify(report);
}
