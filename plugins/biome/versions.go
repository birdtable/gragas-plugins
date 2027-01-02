package main

import (
	"slices"
	"strings"

	"golang.org/x/mod/semver"
)

// added are the rules each release after the lowest served one brought, oldest first. All are in the group nursery.
// They are the difference of the configuration_schema.json that each release's package carries.
var added = []struct{ release, names string }{
	{"2.6.8", "" +
		"noBufferConstructor noConfusingArraySplice noDrizzleDbObjectInsideTransaction noDynamicRequire " +
		"noLateCurrentTargetAccess noMisusedSpread noTailwindRestrictedClasses noTripleSlashReference " +
		"noVueAsyncComputed noVueDefineModelDefault noVueDeprecatedFilter noVueDeprecatedVIs " +
		"noVueExportInScriptSetup noYamlEmptyMapKeys noYamlEmptyMapValues noYamlEmptySequenceEntries " +
		"useCalledWith useExpectToHaveBeenCalled useExpectToHaveBeenCalledTimes usePackageJsonValidLicense " +
		"useSpyOn useTopLevelRequire useValidNamespaceImports useVueConsistentVOnHandlerStyle " +
		"useVueRegisteredComponentNameCasing "},
	{"2.6.9", "" +
		"noArrayDelete noAstroComponentDefaultExport noCanvasToImage noExpectToHaveBeenCalledOnce " +
		"noImmediateMutation noJasmineGlobals noReturnInTest noTailwindConflictingClasses noTestGlobals " +
		"noTestHooks noUnsafeSqliteInterpolation noUselessBind noUselessDefaultAssignment noUselessNestedTernary " +
		"noUselessSetConstruction noVueDuplicateVElseIf noVueNegationElse useBiomeKindSets useBiomeTopLevelTypes " +
		"useConsistentIndexedObjectStyle useDescribeFunctionTitle useEarlyContinue useExpectEqualityMatcher " +
		"useExpectToHaveLength useExpectToStrictEqual useTanstackQueryExhaustiveDependencies " +
		"useTanstackQueryMutationPropertyOrder useTopLevelDescribe "},
	{"2.6.10", "" +
		"noAmd noArrayReduce noBreakInNestedLoop noCollectionBracketAccess noConvexCollectInQuery " +
		"noConvexDuplicateIndexes noConvexOldRegisteredFunctionSyntax noConvexProcessEnv noConvexQueryFilter " +
		"noConvexTimeOrRandomInQueries noConvexTopOfHourCrons noConvexWrongRuntimeImports noDuplicateExports " +
		"noDuplicateIfBranches noMixedReturns noMutableExports noNegatedComparison " +
		"noOuterScopeInIsolatedFunctions noScssDeprecatedColorFunctions noTailwindLegacyImportant " +
		"noTanstackQueryUnstableDeps noUselessReExportAll noVueComputedPropertyCall noVueContentOutsideBlock " +
		"noVueRestrictedComponentOptions useConsistentBooleanProps useConsistentDefaultExportStyle " +
		"useConsistentExistenceIndexCheck useConvexAccessControl useConvexArgsValidator useConvexExplicitTableIds " +
		"useCustomErrorDefinition useElseIf useNegativeIndex useSetMethods useTanstackQueryQueryOptions "},
	{"2.6.11", "" +
		"noUnknownAtRuleDescriptor noUnsafeMemberAccess useAwaitInsteadOfThen useConsistentGenericConstructors " +
		"usePackageJsonValidOs usePromiseParamNames useRegexIgnoreCase useSetHas "},
	{"2.6.12", "" +
		"noArrayReverse noDeclarationsBeforeEarlyExit noDuplicateLogicalOperands noExcessiveNestedCalls " +
		"noMisleadingLineBreaks noMismatchedAccessorTypes noMismatchedArraySpreadFallback noSolidEarlyReturn " +
		"useAsyncPromiseFunction useFormMethod useGithubActionsWorkflowJobName useGithubActionsWorkflowName " +
		"useGithubActionsWorkflowStepName usePlaywrightWebFirstAssertions useSvgViewBox useVueExpose "},
}

// since is the release that brought the rule a key names, and "" where every served release has it.
func since(key string) string {
	name, nursery := strings.CutPrefix(key, "nursery/")
	for _, a := range added {
		if nursery && slices.Contains(strings.Fields(a.names), name) {
			return a.release
		}
	}
	return ""
}

// has says whether Biome at version has the rule. It stops a whole run on a name it does not know.
func has(version, key string) bool {
	first := since(key)
	return first == "" || semver.Compare("v"+version, "v"+first) >= 0
}
