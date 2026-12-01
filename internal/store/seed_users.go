package store

import (
	"errors"

	"github.com/vladcheck/alkogoose/internal/auth"
)

// seedUser is one deterministic seed account.
type seedUser struct {
	email    string
	fullName string
	role     auth.UserRole
	address  string
}

// seedUsers is the full 20-account roster: 3 admins + 17 buyers.
var seedUsers = []seedUser{
	{
		email:    "admin@alkogoose.local",
		fullName: "Александр Волков",
		role:     auth.AdminRole,
		address:  "",
	},
	{
		email:    "sommelier@alkogoose.local",
		fullName: "Елена Соколова",
		role:     auth.AdminRole,
		address:  "",
	},
	{
		email:    "manager@alkogoose.local",
		fullName: "Дмитрий Орлов",
		role:     auth.AdminRole,
		address:  "",
	},
	{
		email:    "ivan.petrov@example.com",
		fullName: "Иван Петров",
		role:     auth.BuyerRole,
		address:  "ул. Тверская, 10, кв. 5",
	},
	{
		email:    "maria.smirnova@example.com",
		fullName: "Мария Смирнова",
		role:     auth.BuyerRole,
		address:  "Ленинградский проспект, 25, кв. 12",
	},
	{
		email:    "alexey.kuznetsov@example.com",
		fullName: "Алексей Кузнецов",
		role:     auth.BuyerRole,
		address:  "ул. Арбат, 7, кв. 3",
	},
	{
		email:    "olga.popova@example.com",
		fullName: "Ольга Попова",
		role:     auth.BuyerRole,
		address:  "Кутузовский проспект, 33, кв. 21",
	},
	{
		email:    "dmitry.sokolov@example.com",
		fullName: "Дмитрий Соколов",
		role:     auth.BuyerRole,
		address:  "ул. Новый Арбат, 15, кв. 8",
	},
	{
		email:    "anna.lebedeva@example.com",
		fullName: "Анна Лебедева",
		role:     auth.BuyerRole,
		address:  "Проспект Мира, 42, кв. 17",
	},
	{
		email:    "sergey.kozlov@example.com",
		fullName: "Сергей Козлов",
		role:     auth.BuyerRole,
		address:  "ул. Большая Никитская, 9, кв. 2",
	},
	{
		email:    "ekaterina.novikova@example.com",
		fullName: "Екатерина Новикова",
		role:     auth.BuyerRole,
		address:  "Варшавское шоссе, 61, кв. 44",
	},
	{
		email:    "nikolay.morozov@example.com",
		fullName: "Николай Морозов",
		role:     auth.BuyerRole,
		address:  "ул. Мясницкая, 18, кв. 6",
	},
	{
		email:    "tatiana.pavlova@example.com",
		fullName: "Татьяна Павлова",
		role:     auth.BuyerRole,
		address:  "Рязанский проспект, 8, кв. 30",
	},
	{
		email:    "andrey.fedorov@example.com",
		fullName: "Андрей Фёдоров",
		role:     auth.BuyerRole,
		address:  "ул. Пречистенка, 12, кв. 4",
	},
	{
		email:    "natalia.egorova@example.com",
		fullName: "Наталья Егорова",
		role:     auth.BuyerRole,
		address:  "Щёлковское шоссе, 27, кв. 51",
	},
	{
		email:    "pavel.semenov@example.com",
		fullName: "Павел Семёнов",
		role:     auth.BuyerRole,
		address:  "ул. Покровка, 22, кв. 9",
	},
	{
		email:    "irina.mikhailova@example.com",
		fullName: "Ирина Михайлова",
		role:     auth.BuyerRole,
		address:  "Дмитровское шоссе, 55, кв. 73",
	},
	{
		email:    "vladimir.stepanov@example.com",
		fullName: "Владимир Степанов",
		role:     auth.BuyerRole,
		address:  "ул. Остоженка, 5, кв. 1",
	},
	{
		email:    "svetlana.alexeeva@example.com",
		fullName: "Светлана Алексеева",
		role:     auth.BuyerRole,
		address:  "Каширское шоссе, 39, кв. 26",
	},
	{
		email:    "oleg.tarasov@example.com",
		fullName: "Олег Тарасов",
		role:     auth.BuyerRole,
		address:  "ул. Земляной Вал, 48, кв. 15",
	},
}

// SeedUsers seeds the fixed 20-account roster (3 admins + 17 buyers).
// Idempotent: emails already present are skipped. Returns newly added count.
func (m *Memory) SeedUsers(adminHash, buyerHash string) int {
	added := 0

	for _, s := range seedUsers {
		hash := buyerHash

		if s.role == auth.AdminRole {
			hash = adminHash
		}

		u, err := m.CreateUser(s.email, hash, s.role)
		if err != nil {
			if errors.Is(err, ErrConflict) {
				continue
			}

			continue
		}

		fullName := s.fullName
		ageVerified := s.role == auth.BuyerRole

		m.UpdateProfile(u.ID, func(p *Profile) {
			p.FullName = fullName
			p.AgeVerified = ageVerified
		})

		if s.role == auth.BuyerRole {
			m.AddAddress(Address{
				ID: "", UserID: u.ID, Label: "home", Line: s.address, City: seedCity,
				Postal: "", IsDefault: true,
			})
		}

		added++
	}

	return added
}
