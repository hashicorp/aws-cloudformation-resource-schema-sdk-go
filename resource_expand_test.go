// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package cfschema_test

import (
	"testing"

	cfschema "github.com/hashicorp/aws-cloudformation-resource-schema-sdk-go"
)

//nolint:paralleltest // newJsonSchemaPath changes the process working directory.
func TestResourceExpand(t *testing.T) {
	testCases := []struct {
		TestDescription     string
		MetaSchemaPath      string
		ResourceSchemaPath  string
		ExpectError         bool
		ExpectPropertyTypes map[string]cfschema.Type
	}{
		{
			TestDescription:    "valid",
			MetaSchemaPath:     "provider.definition.schema.v1.json",
			ResourceSchemaPath: "initech.tps.report.v1.json",
			ExpectPropertyTypes: map[string]cfschema.Type{
				"ApprovalDate":     cfschema.PropertyTypeString,
				"DueDate":          cfschema.PropertyTypeString,
				"Memo":             cfschema.PropertyTypeObject,
				"SecondCopyOfMemo": cfschema.PropertyTypeObject,
			},
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.TestDescription, func(t *testing.T) {
			resource := loadAndValidateResourceSchema(t, testCase.MetaSchemaPath, testCase.ResourceSchemaPath)

			err := resource.Expand()

			if err != nil && !testCase.ExpectError {
				t.Fatalf("unexpected error: %s", err)
			}

			if err == nil && testCase.ExpectError {
				t.Fatal("expected error, got none")
			}

			for propertyName, expectedPropertyType := range testCase.ExpectPropertyTypes {
				property, ok := resource.Properties[propertyName]

				if !ok {
					t.Errorf("expected resource property (%s), got none", propertyName)
					continue
				}

				if property.Type == nil {
					t.Errorf("unexpected resource property (%s) type, got none", propertyName)
					continue
				}

				if actual, expected := *property.Type, expectedPropertyType; actual != expected {
					t.Errorf("expected resource property (%s) type (%s), got: %s", propertyName, expected, actual)
				}
			}
		})
	}
}

//nolint:paralleltest // newJsonSchemaPath changes the process working directory.
func TestResourceExpand_NestedDefinition(t *testing.T) {
	testCases := []struct {
		TestDescription      string
		MetaSchemaPath       string
		ResourceSchemaPath   string
		ExpectError          bool
		PropertyPath         []string
		ExpectedPropertyType cfschema.Type
	}{
		{
			TestDescription:      "valid",
			MetaSchemaPath:       "provider.definition.schema.v1.json",
			ResourceSchemaPath:   "AWS_ECS_Cluster.json",
			PropertyPath:         []string{"Configuration", "ExecuteCommandConfiguration", "LogConfiguration", "CloudWatchEncryptionEnabled"},
			ExpectedPropertyType: cfschema.PropertyTypeBoolean,
		},
		{
			TestDescription:      "valid in array",
			MetaSchemaPath:       "provider.definition.schema.v1.json",
			ResourceSchemaPath:   "AWS_WAFv2_RuleGroup.json",
			PropertyPath:         []string{"Rules", "Action", "Allow", "CustomRequestHandling", "InsertHeaders", "Name"},
			ExpectedPropertyType: cfschema.PropertyTypeString,
		},
		{
			TestDescription:      "no type specified",
			MetaSchemaPath:       "provider.definition.schema.v1.json",
			ResourceSchemaPath:   "AWS_IoT_JobTemplate.json",
			PropertyPath:         []string{"PresignedUrlConfig", "ExpiresInSec"},
			ExpectedPropertyType: cfschema.PropertyTypeInteger,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.TestDescription, func(t *testing.T) {
			resource := loadAndValidateResourceSchema(t, testCase.MetaSchemaPath, testCase.ResourceSchemaPath)

			err := resource.Expand()

			if err != nil && !testCase.ExpectError {
				t.Fatalf("unexpected error: %s", err)
			}

			if err == nil && testCase.ExpectError {
				t.Fatal("expected error, got none")
			}

			properties := resource.Properties
			for i, propertyName := range testCase.PropertyPath {
				property, ok := properties[propertyName]

				if !ok {
					t.Fatalf("expected resource property (%s), got none", propertyName)
				}

				if property.Type == nil {
					if len(property.Properties) > 0 {
						properties = property.Properties
						continue
					} else {
						t.Fatalf("unexpected resource property (%s) type, got none", propertyName)
					}
				}

				if i == len(testCase.PropertyPath)-1 {
					if actual, expected := *property.Type, testCase.ExpectedPropertyType; actual != expected {
						t.Errorf("expected resource property (%s) type (%s), got: %s", propertyName, expected, actual)
					}
				} else {
					switch typ := (*property.Type).String(); typ {
					case cfschema.PropertyTypeArray:
						properties = property.Items.Properties
					case cfschema.PropertyTypeObject:
						properties = property.Properties
					default:
						t.Fatalf("resource property (%s) type (%s)", propertyName, typ)
					}
				}
			}
		})
	}
}

//nolint:paralleltest // newJsonSchemaPath changes the process working directory.
func TestResourceExpand_PatternProperties(t *testing.T) {
	testCases := []struct {
		TestDescription      string
		MetaSchemaPath       string
		ResourceSchemaPath   string
		ExpectError          bool
		PropertyPath         []string
		ExpectedPropertyType cfschema.Type
	}{
		{
			TestDescription:      "valid",
			MetaSchemaPath:       "provider.definition.schema.v1.json",
			ResourceSchemaPath:   "AWS_GreengrassV2_ComponentVersion.json",
			PropertyPath:         []string{"LambdaFunction", "ComponentDependencies", "VersionRequirement"},
			ExpectedPropertyType: cfschema.PropertyTypeString,
		},
		{
			TestDescription:      "valid no type specified",
			MetaSchemaPath:       "provider.definition.schema.v1.json",
			ResourceSchemaPath:   "AWS_ApiGatewayV2_RouteResponse.json",
			PropertyPath:         []string{"ResponseParameters", "Required"},
			ExpectedPropertyType: cfschema.PropertyTypeBoolean,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.TestDescription, func(t *testing.T) {
			resource := loadAndValidateResourceSchema(t, testCase.MetaSchemaPath, testCase.ResourceSchemaPath)

			err := resource.Expand()

			if err != nil && !testCase.ExpectError {
				t.Fatalf("unexpected error: %s", err)
			}

			if err == nil && testCase.ExpectError {
				t.Fatal("expected error, got none")
			}

			properties := resource.Properties
			var patternProperties map[string]*cfschema.Property
			for i, propertyName := range testCase.PropertyPath {
				property, ok := properties[propertyName]

				if !ok {
					if len(patternProperties) == 1 {
						for _, v := range patternProperties {
							property = v
						}

						if actual, expected := *property.Type, cfschema.Type(cfschema.PropertyTypeObject); actual != expected {
							t.Fatalf("expected resource property (%s) type (%s), got: %s", propertyName, expected, actual)
						}

						property, ok = property.Properties[propertyName]

						if !ok {
							t.Fatalf("expected resource property (%s), got none", propertyName)
						}
					} else {
						t.Fatalf("expected resource property (%s), got none", propertyName)
					}
				}

				propertyType := cfschema.Type(cfschema.PropertyTypeObject)
				if property.Type != nil {
					propertyType = *property.Type
				}

				if i == len(testCase.PropertyPath)-1 {
					if actual, expected := propertyType, testCase.ExpectedPropertyType; actual != expected {
						t.Errorf("expected resource property (%s) type (%s), got: %s", propertyName, expected, actual)
					}
				} else {
					if actual, expected := propertyType, cfschema.Type(cfschema.PropertyTypeObject); actual != expected {
						t.Fatalf("expected resource property (%s) type (%s), got: %s", propertyName, expected, actual)
					}

					patternProperties = property.PatternProperties
					properties = property.Properties
				}
			}
		})
	}
}

//nolint:paralleltest // newJsonSchemaPath changes the process working directory.
func TestResourceExpand_SecondLevelNestedDefinition(t *testing.T) {
	testCases := []struct {
		TestDescription      string
		MetaSchemaPath       string
		ResourceSchemaPath   string
		ExpectError          bool
		PropertyPath         []string
		ExpectedPropertyType cfschema.Type
	}{
		{
			TestDescription:      "valid 1 level simple",
			MetaSchemaPath:       "provider.definition.schema.v1.json",
			ResourceSchemaPath:   "AWS_ImageBuilder_DistributionConfiguration.json",
			PropertyPath:         []string{"Distributions", "Region"},
			ExpectedPropertyType: cfschema.PropertyTypeString,
		},
		{
			TestDescription:      "valid 1 level object",
			MetaSchemaPath:       "provider.definition.schema.v1.json",
			ResourceSchemaPath:   "AWS_ImageBuilder_DistributionConfiguration.json",
			PropertyPath:         []string{"Distributions", "ContainerDistributionConfiguration", "TargetRepository"},
			ExpectedPropertyType: cfschema.PropertyTypeObject,
		},
		{
			TestDescription:      "valid 2 level simple",
			MetaSchemaPath:       "provider.definition.schema.v1.json",
			ResourceSchemaPath:   "AWS_ImageBuilder_DistributionConfiguration.json",
			PropertyPath:         []string{"Distributions", "ContainerDistributionConfiguration", "TargetRepository", "RepositoryName"},
			ExpectedPropertyType: cfschema.PropertyTypeString,
		},
		{
			TestDescription:      "unwrap oneOf type object, single entry with ref",
			MetaSchemaPath:       "provider.definition.schema.v1.json",
			ResourceSchemaPath:   "AWS_S3ObjectLambda_AccessPoint.json",
			PropertyPath:         []string{"ObjectLambdaConfiguration", "TransformationConfigurations", "ContentTransformation", "AwsLambda", "FunctionArn"},
			ExpectedPropertyType: cfschema.PropertyTypeString,
		},
		{
			TestDescription:      "unwrap allOf type object, single entry with ref",
			MetaSchemaPath:       "provider.definition.schema.v1.json",
			ResourceSchemaPath:   "AWS_SES_MailManagerIngressPoint.json",
			PropertyPath:         []string{"NetworkConfiguration", "PublicNetworkConfiguration", "IpType"},
			ExpectedPropertyType: cfschema.PropertyTypeString,
		},
		{
			TestDescription:      "unwrap oneOf type empty, single entry with refs",
			MetaSchemaPath:       "provider.definition.schema.v1.json",
			ResourceSchemaPath:   "AWS_S3Outposts_Bucket.json",
			PropertyPath:         []string{"LifecycleConfiguration", "Rules", "Filter", "AndOperator", "Prefix"},
			ExpectedPropertyType: cfschema.PropertyTypeString,
		},
		{
			TestDescription:      "unwrap oneOf type object, multiple entries with refs",
			MetaSchemaPath:       "provider.definition.schema.v1.json",
			ResourceSchemaPath:   "AWS_S3_StorageLens.json",
			PropertyPath:         []string{"StorageLensConfiguration", "DataExport", "S3BucketDestination", "Encryption", "SSEKMS", "KeyId"},
			ExpectedPropertyType: cfschema.PropertyTypeString,
		},
		{
			TestDescription:      "valid 2 level array of objects",
			MetaSchemaPath:       "provider.definition.schema.v1.json",
			ResourceSchemaPath:   "AWS_Forecast_Dataset.json",
			PropertyPath:         []string{"Tags", "Key"},
			ExpectedPropertyType: cfschema.PropertyTypeString,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.TestDescription, func(t *testing.T) {
			resource := loadAndValidateResourceSchema(t, testCase.MetaSchemaPath, testCase.ResourceSchemaPath)

			err := resource.Expand()

			if err != nil && !testCase.ExpectError {
				t.Fatalf("unexpected error: %s", err)
			}

			if err == nil && testCase.ExpectError {
				t.Fatal("expected error, got none")
			}

			properties := resource.Properties
			for i, propertyName := range testCase.PropertyPath {
				property, ok := properties[propertyName]

				if !ok {
					t.Fatalf("expected resource property (%s), got none", propertyName)
				}

				if property.Type == nil {
					t.Fatalf("unexpected resource property (%s) type, got none", propertyName)
				}

				if i == len(testCase.PropertyPath)-1 {
					if actual, expected := *property.Type, testCase.ExpectedPropertyType; actual != expected {
						t.Errorf("expected resource property (%s) type (%s), got: %s", propertyName, expected, actual)
					}
				} else {
					switch typ := (*property.Type).String(); typ {
					case cfschema.PropertyTypeArray:
						properties = property.Items.Properties
					case cfschema.PropertyTypeObject:
						properties = property.Properties
					default:
						t.Fatalf("resource property (%s) type (%s)", propertyName, typ)
					}
				}
			}
		})
	}
}

// Definitions that are only a reference to another definition must be followed
// to the end of the chain, whatever order Expand visits the Definitions map in.
//
//nolint:paralleltest // newJsonSchemaPath changes the process working directory.
func TestResourceExpand_ReferenceChain(t *testing.T) {
	testCases := []struct {
		TestDescription         string
		ResourceSchemaPath      string
		PropertyPath            []string
		ExpectedPropertyType    cfschema.Type
		ExpectedItemsType       cfschema.Type
		ExpectedItemDescription string
	}{
		{
			TestDescription:      "array items alias",
			ResourceSchemaPath:   "AWS_Logs_Transformer.json",
			PropertyPath:         []string{"TransformerConfig", "Csv", "Columns"},
			ExpectedPropertyType: cfschema.PropertyTypeArray,
			ExpectedItemsType:    cfschema.PropertyTypeString,
		},
		{
			TestDescription:      "array items alias in required object",
			ResourceSchemaPath:   "AWS_Logs_Transformer.json",
			PropertyPath:         []string{"TransformerConfig", "DateTimeConverter", "MatchPatterns"},
			ExpectedPropertyType: cfschema.PropertyTypeArray,
			ExpectedItemsType:    cfschema.PropertyTypeString,
		},
		{
			TestDescription:         "array items alias chain",
			ResourceSchemaPath:      "initech.reference.chain.v1.json",
			PropertyPath:            []string{"Processors", "Columns"},
			ExpectedPropertyType:    cfschema.PropertyTypeArray,
			ExpectedItemsType:       cfschema.PropertyTypeString,
			ExpectedItemDescription: "A column name.",
		},
		{
			TestDescription:      "property alias chain",
			ResourceSchemaPath:   "initech.reference.chain.v1.json",
			PropertyPath:         []string{"Processors", "Pattern"},
			ExpectedPropertyType: cfschema.PropertyTypeString,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.TestDescription, func(t *testing.T) {
			// Map iteration order is random, so expand repeatedly.
			for range 50 {
				resource := loadAndValidateResourceSchema(t, "provider.definition.schema.v1.json", testCase.ResourceSchemaPath)

				if err := resource.Expand(); err != nil {
					t.Fatalf("unexpected error: %s", err)
				}

				var property *cfschema.Property
				properties := resource.Properties
				for _, propertyName := range testCase.PropertyPath {
					var ok bool
					property, ok = properties[propertyName]

					if !ok {
						t.Fatalf("expected resource property (%s), got none", propertyName)
					}

					if property.Type == nil {
						t.Fatalf("unexpected resource property (%s) type, got none", propertyName)
					}

					if property.Type.String() == cfschema.PropertyTypeArray {
						properties = property.Items.Properties
					} else {
						properties = property.Properties
					}
				}

				if property.Ref != nil {
					t.Fatalf("unexpected unresolved reference: %s", *property.Ref)
				}

				if actual, expected := *property.Type, testCase.ExpectedPropertyType; actual != expected {
					t.Fatalf("expected property type (%s), got: %s", expected, actual)
				}

				if testCase.ExpectedItemsType == "" {
					continue
				}

				if property.Items.Ref != nil {
					t.Fatalf("unexpected unresolved items reference: %s", *property.Items.Ref)
				}

				if property.Items.Type == nil {
					t.Fatal("unexpected items type, got none")
				}

				if actual, expected := *property.Items.Type, testCase.ExpectedItemsType; actual != expected {
					t.Fatalf("expected items type (%s), got: %s", expected, actual)
				}

				if expected := testCase.ExpectedItemDescription; expected != "" {
					if actual := property.Items.Description; actual == nil || *actual != expected {
						t.Fatalf("expected items description (%s), got: %v", expected, actual)
					}
				}
			}
		})
	}
}

// A definition that references itself, directly or through another
// definition, cannot be resolved and is left as a reference.
//
//nolint:paralleltest // newJsonSchemaPath changes the process working directory.
func TestResourceExpand_ReferenceCycle(t *testing.T) {
	resource := loadAndValidateResourceSchema(t, "provider.definition.schema.v1.json", "initech.reference.chain.v1.json")

	if err := resource.Expand(); err != nil {
		t.Fatalf("unexpected error: %s", err)
	}

	for _, definitionName := range []string{"Loop", "LoopA", "LoopB"} {
		if resource.Definitions[definitionName].Ref == nil {
			t.Errorf("expected definition (%s) to keep its reference", definitionName)
		}
	}
}
