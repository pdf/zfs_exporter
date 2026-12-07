package zfs

import (
	"strings"
)

// datasetGetJSON is the output of `zfs get -j`.
type datasetGetJSON struct {
	headerJSON
	Datasets map[string]entityJSON `json:"datasets"`
}

func (datasetGetJSON) command() string { return `zfs get` }
func (datasetGetJSON) versMajor() int  { return 0 }

type datasetsJSONImpl struct {
	run  Runner
	pool string
	kind DatasetKind
}

func (d datasetsJSONImpl) Pool() string {
	return d.pool
}

func (d datasetsJSONImpl) Kind() DatasetKind {
	return d.kind
}

func (d datasetsJSONImpl) Properties(props ...string) ([]DatasetProperties, error) {
	var v datasetGetJSON
	if err := executeJSON(d.run, &v, `zfs`, `get`, `-jpr`, `-t`, string(d.kind), strings.Join(props, `,`), d.pool); err != nil {
		return nil, err
	}
	result := make([]DatasetProperties, 0, len(v.Datasets))
	for key, dataset := range v.Datasets {
		if dataset.Name != key || !inPool(d.pool, dataset.Name) {
			return nil, ErrInvalidOutput
		}
		result = append(result, &datasetPropertiesImpl{
			datasetName: dataset.Name,
			properties:  dataset.values(),
		})
	}
	return result, nil
}

// inPool reports whether a dataset, volume or snapshot name belongs to pool.
func inPool(pool, name string) bool {
	rest, ok := strings.CutPrefix(name, pool)
	return ok && (rest == `` || rest[0] == '/' || rest[0] == '@')
}

func newDatasetsJSONImpl(run Runner, pool string, kind DatasetKind) datasetsJSONImpl {
	return datasetsJSONImpl{
		run:  run,
		pool: pool,
		kind: kind,
	}
}
