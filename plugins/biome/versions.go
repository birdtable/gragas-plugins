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

// removed are the rules a served release took away.
var removed = []struct{ release, names string }{
	{"2.6.12", "noArrayForEach"},
}

// lacks says why Biome at version has no rule of this key, and "" where it has it. It stops a whole run on a name it
// does not know.
func lacks(version, key string) string {
	name, nursery := strings.CutPrefix(key, "nursery/")
	if !nursery {
		return ""
	}
	for _, a := range added {
		if slices.Contains(strings.Fields(a.names), name) && semver.Compare("v"+version, "v"+a.release) < 0 {
			return "is there from " + a.release
		}
	}
	for _, r := range removed {
		if slices.Contains(strings.Fields(r.names), name) && semver.Compare("v"+version, "v"+r.release) >= 0 {
			return "went away in " + r.release
		}
	}
	return ""
}
