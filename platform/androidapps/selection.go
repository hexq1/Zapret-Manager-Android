package androidapps

import (
	"errors"
	"slices"
)

var ErrSelection = errors.New("Состав приложений изменился. Обновите список и выберите приложения заново")

func Selection(catalog, selection []ID) ([]int, error) {
	if len(selection) == 0 || len(selection) > 1024 {
		return nil, errors.New("Выберите от 1 до 1024 приложений")
	}
	available := make(map[ID]bool, len(catalog))
	owners := map[int]int{}
	for _, a := range catalog {
		available[a] = true
		owners[a.UID]++
	}
	seen := map[int]bool{}
	ids := make([]int, 0, len(selection))
	for _, a := range selection {
		if a.UID < 10000 || a.UID > 19999 || a.Package == "org.zapret.platform" || !available[a] || seen[a.UID] || owners[a.UID] != 1 {
			return nil, ErrSelection
		}
		seen[a.UID] = true
		ids = append(ids, a.UID)
	}
	slices.Sort(ids)
	return ids, nil
}
