import Foundation

var checks = 0
func check(_ condition: @autoclosure () -> Bool, _ message: String) {
	checks += 1
	if !condition() { fatalError(message) }
}
runKeyEventTests()
try runProcessLifecycleTests()
print("PASS: \(checks) native assertions; shared input behavior is tested in Go")
