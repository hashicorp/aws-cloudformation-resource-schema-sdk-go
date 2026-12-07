// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package cfschema

import (
	"fmt"
	"maps"
)

// Expand replaces all Definition and Property JSON Pointer references with their content.
// This functionality removes the need for recursive logic when accessing Definitions and Properties.
// In unresolved form nested properties are not allowed, instead nested properties use a '$ref' JSON Pointer to reference a definition.
// See https://docs.aws.amazon.com/cloudformation-cli/latest/userguide/resource-type-schema.html#schema-properties-properties.
func (r *Resource) Expand() error {
	if r == nil {
		return nil
	}

	err := r.ResolveProperties(r.Definitions)

	if err != nil {
		return fmt.Errorf("expanding Resource (%s) Definitions: %w", *r.TypeName, err)
	}

	err = r.ResolveProperties(r.Properties)

	if err != nil {
		return fmt.Errorf("expanding Resource (%s) Properties: %w", *r.TypeName, err)
	}

	return nil
}

// ResolveProperties resolves all References in a top-level name-to-property map.
// In theory unresolved form nested properties are not allowed but in practice they do occur,
// so support arbitrarily deeply nested references.
func (r *Resource) ResolveProperties(properties map[string]*Property) error {
	for propertyName, property := range properties {
		// For example:
		//
		// "Configuration": {
		//   "$ref": "#/definitions/ClusterConfiguration"
		// }
		resolved, err := r.ResolveProperty(property)

		if err != nil {
			return fmt.Errorf("resolving %s: %w", propertyName, err)
		}

		if resolved {
			continue
		}

		switch property.Type.String() {
		case PropertyTypeArray:
			// For example:
			//
			// "DefaultCapacityProviderStrategy": {
			//   "type": "array",
			//   "items": {
			//     "$ref": "#/definitions/CapacityProviderStrategyItem"
			//   }
			// }
			resolved, err = r.ResolveProperty(property.Items)

			if err != nil {
				return fmt.Errorf("resolving %s Items: %w", propertyName, err)
			}

			if resolved {
				continue
			}

			if property.Items.Type.String() == PropertyTypeObject {
				// For example:
				//
				// "Tags": {
				// 	"type": "array",
				// 	"items": {
				// 		"type": "object",
				// 		"properties": {
				// 			"Key": {"$ref": "#/definitions/Key"},
				// 			"Value": {"$ref": "#/definitions/Value"}
				// 		},
				// 	},
				// }
				err = r.ResolveProperties(property.Items.Properties)

				if err != nil {
					return fmt.Errorf("resolving %s Items.Properties: %w", propertyName, err)
				}
			}

		case PropertyTypeObject, "":
			err = r.UnwrapOneOfProperties(property)

			if err != nil {
				return fmt.Errorf("unwrapping %s OneOf Properties: %w", propertyName, err)
			}

			err = r.UnwrapAllOfProperties(property)

			if err != nil {
				return fmt.Errorf("unwrapping %s AllOf Properties: %w", propertyName, err)
			}

			// For example:
			//
			// "ClusterConfiguration": {
			//   "type": "object",
			//   "properties": {
			//     "ExecuteCommandConfiguration": {
			//       "$ref": "#/definitions/ExecuteCommandConfiguration"
			//     }
			//   }
			// }
			//
			// or
			//
			// "PresignedUrlConfig": {
			//   "properties": {
			//     "RoleArn": {
			//       "$ref": "#/definitions/RoleArn"
			//     },
			//     "ExpiresInSec": {
			//       "$ref": "#/definitions/ExpiresInSec"
			//     }
			//   }
			// }

			err = r.ResolveProperties(property.Properties)

			if err != nil {
				return fmt.Errorf("resolving %s Properties: %w", propertyName, err)
			}

			// For example:
			//
			// "LambdaFunctionRecipeSource": {
			//   "type": "object",
			//   "properties": {
			//     "ComponentDependencies": {
			//       "type": "object",
			//       "patternProperties": {
			//         "": {
			//           "$ref": "#/definitions/ComponentDependencyRequirement"
			//         }
			//       }
			//     }
			//   }
			// }
			//
			// or
			//
			// "RouteParameters": {
			// 	 "patternProperties": {
			// 	   "": {
			// 		 "$ref": "#/definitions/ParameterConstraints"
			// 	   }
			// 	 },
			//   "additionalProperties": false
			//  }

			err = r.ResolveProperties(property.PatternProperties)

			if err != nil {
				return fmt.Errorf("resolving %s PatternProperties: %w", propertyName, err)
			}
		}
	}

	return nil
}

// ResolveProperty resolves any Reference (JSON Pointer) in a Property.
// A Reference to a Definition that is itself only a Reference is followed to the end of the chain, for example:
//
//	"Columns": {"type": "array", "items": {"$ref": "#/definitions/Column"}}
//	"Column": {"$ref": "#/definitions/NonEmptyString"}
//
// A Reference cycle (a Definition that references itself, directly or indirectly) is left unresolved.
// Returns whether a Reference was resolved.
func (r *Resource) ResolveProperty(property *Property) (bool, error) {
	if property == nil || property.Ref == nil {
		return false, nil
	}

	seen := make(map[Reference]struct{})

	for property.Ref != nil {
		ref := *property.Ref

		if _, ok := seen[ref]; ok {
			break
		}

		seen[ref] = struct{}{}

		defaultValue := property.Default
		description := property.Description
		resolution, err := r.ResolveReference(ref)

		if err != nil {
			return false, err
		}

		err = r.UnwrapOneOfProperties(resolution)

		if err != nil {
			return false, err
		}

		err = r.UnwrapAllOfProperties(resolution)

		if err != nil {
			return false, err
		}

		*property = *resolution

		// Ensure that any default value is not lost.
		if defaultValue != nil {
			property.Default = defaultValue
		}

		// Prefer any description from the unresolved property.
		if description != nil && *description != "" {
			property.Description = description
		}
	}

	return true, nil
}

// UnwrapOneOfProperties unwraps a set of properties nested in a oneOf element.
func (r *Resource) UnwrapOneOfProperties(property *Property) error {
	if len(property.Properties) == 0 && len(property.PatternProperties) == 0 && len(property.OneOf) > 0 {
		// For example:
		//
		// "ContentTransformation": {
		//   "type": "object",
		//   "oneOf": [
		//     {
		//       "additionalProperties": false,
		//       "properties": {
		//         "AwsLambda": {
		//           "$ref": "#/definitions/AwsLambda"
		//         }
		//       },
		//       "required": [
		//         "AwsLambda"
		//       ]
		//     }
		//   ]
		// }
		unwrappedProperties := make(map[string]*Property)

		for _, propertySubschema := range property.OneOf {
			for propertyName, property := range propertySubschema.Properties {
				unwrappedProperties[propertyName] = property
			}
		}

		property.OneOf = nil
		property.Properties = unwrappedProperties
		typ := Type(PropertyTypeObject)
		property.Type = &typ
	}

	return nil
}

func (r *Resource) UnwrapAllOfProperties(property *Property) error {
	/*
	   "PublicNetworkConfiguration": {
	     "type": "object",
	     "properties": {
	       "IpType": {
	         "allOf": [
	           {
	             "$ref": "#/definitions/IpType"
	           },
	           {
	             "default": "IPV4"
	           }
	         ]
	       }
	     },
	     "required": [
	       "IpType"
	     ],
	     "additionalProperties": false
	   },
	*/

	if len(property.Properties) == 0 && len(property.PatternProperties) == 0 && len(property.AllOf) > 0 {
		var ref Reference
		var defaultValue any
		unwrappedProperties := make(map[string]*Property)
		for _, propertySubschema := range property.AllOf {

			if propertySubschema.Ref != "" {
				ref = Reference(propertySubschema.Ref)
			}

			if propertySubschema.Default != nil {
				defaultValue = propertySubschema.Default
			}

			// write properties if they exist
			maps.Copy(unwrappedProperties, propertySubschema.Properties)
		}

		if ref.String() != "" {
			property.AllOf = nil
			property.Ref = &ref

			if defaultValue != nil {
				property.Default = defaultValue
				typ := defaultValuePropertyType(defaultValue)
				property.Type = &typ
			}
		} else {
			property.AllOf = nil
			property.Properties = unwrappedProperties
			typ := Type(PropertyTypeObject)
			property.Type = &typ
		}
	}

	return nil
}

func defaultValuePropertyType(defaultValue any) Type {
	switch defaultValue.(type) {
	case string:
		return PropertyTypeString
	case bool:
		return PropertyTypeBoolean
	case float64:
		return PropertyTypeNumber
	case int:
		return PropertyTypeInteger
	case []any:
		return PropertyTypeArray
	case map[string]any:
		return PropertyTypeObject
	default:
		return PropertyTypeNull
	}
}
