package crd

import (
	"fmt"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// manifest builds a CRD from the properties of forProvider, in flow style.
func manifest(forProvider string, requiredByRule ...string) string {
	var rules []string
	for _, r := range requiredByRule {
		rules = append(rules, fmt.Sprintf("{message: spec.forProvider.%s is a required parameter, rule: 'true'}", r))
	}
	return fmt.Sprintf(`
spec:
  group: example.org
  names: {kind: Widget}
  versions:
  - name: v1alpha1
    served: true
    schema:
      openAPIV3Schema:
        properties:
          spec:
            type: object
            x-kubernetes-validations: [%s]
            properties:
              forProvider: {type: object, %s}
`, strings.Join(rules, ", "), forProvider)
}

func TestCompare(t *testing.T) {
	type args struct{ before, after string }
	type want struct {
		changes []string
		err     bool
	}
	base := manifest("properties: {name: {type: string}, size: {type: string}}")
	cases := map[string]struct {
		reason string
		args   args
		want   want
	}{
		"Same":           {args: args{before: base, after: base}},
		"NewKind":        {args: args{after: base}, want: want{changes: []string{"ok : new kind"}}},
		"RemovedKind":    {args: args{before: base}, want: want{changes: []string{"BREAK : kind removed"}}},
		"NotACRD":        {args: args{before: "kind: Secret", after: base}, want: want{err: true}},
		"RemovedVersion": {args: args{before: base, after: strings.Replace(base, "v1alpha1", "v1beta1", 1)}, want: want{changes: []string{"BREAK : version no longer served", "ok : new version"}}},
		"RequiredToOptional": {
			reason: "A field that becomes optional accepts every object that was valid before.",
			args:   args{before: manifest("required: [name], properties: {name: {type: string}}"), after: manifest("properties: {name: {type: string}}")},
			want:   want{changes: []string{"ok forProvider.name: now optional"}},
		},
		"RequiredToOptionalByRule": {
			args: args{before: manifest("properties: {name: {type: string}}", "name"), after: manifest("properties: {name: {type: string}}")},
			want: want{changes: []string{"ok forProvider.name: now optional"}},
		},
		"OptionalToRequiredByRule": {
			args: args{before: manifest("properties: {name: {type: string}}"), after: manifest("properties: {name: {type: string}}", "name")},
			want: want{changes: []string{"BREAK forProvider.name: now required"}},
		},
		"NewRequiredField": {
			args: args{before: base, after: manifest("properties: {name: {type: string}, size: {type: string}, color: {type: string}}", "color")},
			want: want{changes: []string{"BREAK forProvider.color: new required field"}},
		},
		"NewOptionalField": {
			args: args{before: base, after: manifest("properties: {name: {type: string}, size: {type: string}, color: {type: string}}")},
			want: want{changes: []string{"ok forProvider.color: added"}},
		},
		"NewObjectWithRequiredChild": {
			reason: "The child is only required if the new optional object is set.",
			args:   args{before: base, after: manifest("properties: {name: {type: string}, size: {type: string}, box: {type: object, required: [lid], properties: {lid: {type: string}}}}")},
			want:   want{changes: []string{"ok forProvider.box: added"}},
		},
		"StringToObject": {
			reason: "The fields of the new object aren't changes of their own.",
			args:   args{before: base, after: manifest("properties: {name: {type: string}, size: {type: object, properties: {large: {type: object}}}}")},
			want:   want{changes: []string{"BREAK forProvider.size: type changed from string to object"}},
		},
		"RemovedObject": {
			args: args{before: manifest("properties: {name: {type: string}, box: {type: object, properties: {lid: {type: string}}}}"), after: manifest("properties: {name: {type: string}}")},
			want: want{changes: []string{"BREAK forProvider.box: removed"}},
		},
		"ChangeInAList": {
			args: args{before: manifest("properties: {list: {type: array, items: {type: object, properties: {a: {type: string}}}}}"), after: manifest("properties: {list: {type: array, items: {type: object, properties: {a: {type: integer}}}}}")},
			want: want{changes: []string{"BREAK forProvider.list[].a: type changed from string to integer"}},
		},
		"ChangeInAMap": {
			args: args{before: manifest("properties: {map: {type: object, additionalProperties: {type: string}}}"), after: manifest("properties: {map: {type: object, additionalProperties: {type: number}}}")},
			want: want{changes: []string{"BREAK forProvider.map{}: type changed from string to number"}},
		},
		"EnumNarrowed": {
			args: args{before: manifest("properties: {size: {type: string, enum: [a, b]}}"), after: manifest("properties: {size: {type: string, enum: [a, c]}}")},
			want: want{changes: []string{"BREAK forProvider.size: accepts fewer values"}},
		},
		"EnumWidened": {
			args: args{before: manifest("properties: {size: {type: string, enum: [a, b]}}"), after: manifest("properties: {size: {type: string, enum: [a, b, c]}}")},
			want: want{changes: []string{"ok forProvider.size: accepts more values"}},
		},
		"EnumAdded": {
			args: args{before: manifest("properties: {size: {type: string}}"), after: manifest("properties: {size: {type: string, enum: [a]}}")},
			want: want{changes: []string{"BREAK forProvider.size: accepts fewer values"}},
		},
		"DescriptionChanged": {
			args: args{before: manifest("properties: {size: {type: string, description: one}}"), after: manifest("properties: {size: {type: string, description: two}}")},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			changes, err := Compare(tc.args.before, tc.args.after)
			got := want{err: err != nil}
			for _, c := range changes {
				verdict := "ok"
				if c.Breaking {
					verdict = "BREAK"
				}
				got.changes = append(got.changes, fmt.Sprintf("%s %s: %s", verdict, strings.TrimPrefix(c.Path, "spec."), c.Summary))
			}
			if diff := cmp.Diff(tc.want, got, cmp.AllowUnexported(want{})); diff != "" {
				t.Errorf("%s\n-want, +got:\n%s", tc.reason, diff)
			}
		})
	}
}
