package service

import "nuitdelinfo/backend/internal/model"

// defaultTemplates renvoie les protocoles prédéfinis de l'explorateur.
func defaultTemplates() []*model.MissionTemplate {
	return []*model.MissionTemplate{
		{
			ID:                 "sortie-extravehiculaire",
			Name:               "Sortie extravéhiculaire",
			Description:        "Sortie à pied hors du camp. La check-list s'adapte à la durée et à la difficulté.",
			Kind:               model.KindOuting,
			DefaultDurationMin: 240,
			DefaultDifficulty:  2,
			Items: []model.TemplateItem{
				{Label: "Eau", Category: "eau", Critical: true, PerHour: 0.5, Unit: "L"},
				{Label: "Rations de nourriture", Category: "alimentation", Critical: true, PerHour: 0.25, Unit: "ration(s)"},
				{Label: "Téléphone chargé", Category: "energie", Critical: true, Auto: model.AutoBattery},
				{Label: "GPS actif et précis", Category: "communication", Critical: true, Auto: model.AutoGPS},
				{Label: "Liaison avec le QG", Category: "communication", Critical: true, Auto: model.AutoNetwork},
				{Label: "Radio chargée et testée", Category: "communication", Critical: true},
				{Label: "Pas de danger météo pendant la sortie", Category: "securite", Critical: true, Auto: model.AutoWeather},
				{Label: "Test de vigilance réussi", Category: "sante", Critical: true, Auto: model.AutoVigilance},
				{Label: "Trousse de secours", Category: "securite", Critical: true},
				{Label: "Couverture de survie", Category: "securite", Critical: true},
				{Label: "Protection solaire (chapeau, lunettes, crème)", Category: "sante"},
				{Label: "Batterie externe", Category: "energie", MinDuration: 180},
				{Label: "Lampe frontale", Category: "materiel", MinDuration: 300},
				{Label: "Kit anti-venin", Category: "securite", Critical: true, MinDifficulty: 2},
				{Label: "Balise de détresse", Category: "securite", Critical: true, MinDifficulty: 3},
				{Label: "Itinéraire communiqué au QG", Category: "communication"},
			},
		},
		{
			ID:                 "maintenance-panneaux-solaires",
			Name:               "Maintenance des panneaux solaires",
			Description:        "Nettoyage et contrôle de la production électrique du camp.",
			Kind:               model.KindMaintenance,
			DefaultDurationMin: 60,
			DefaultDifficulty:  1,
			Items: []model.TemplateItem{
				{Label: "Couper le disjoncteur des panneaux", Category: "securite", Critical: true},
				{Label: "Gants isolants", Category: "securite", Critical: true},
				{Label: "Nettoyer les panneaux (sable, poussière)", Category: "energie"},
				{Label: "Vérifier câbles et connecteurs", Category: "energie", Critical: true},
				{Label: "Mesurer la tension à vide", Category: "energie"},
				{Label: "Remettre en service et vérifier la production", Category: "energie", Critical: true},
			},
		},
		{
			ID:                 "maintenance-eolienne",
			Name:               "Entretien de l'éolienne",
			Description:        "Contrôle mécanique et électrique de l'éolienne du camp.",
			Kind:               model.KindMaintenance,
			DefaultDurationMin: 90,
			DefaultDifficulty:  2,
			Items: []model.TemplateItem{
				{Label: "Pas de vent violent ni d'orage prévu", Category: "securite", Critical: true, Auto: model.AutoWeather},
				{Label: "Mettre l'éolienne en frein", Category: "securite", Critical: true},
				{Label: "Harnais et casque", Category: "securite", Critical: true},
				{Label: "Contrôler l'état des pales", Category: "materiel"},
				{Label: "Graisser le roulement", Category: "materiel"},
				{Label: "Vérifier le régulateur de charge", Category: "energie", Critical: true},
				{Label: "Relancer et vérifier la production", Category: "energie", Critical: true},
			},
		},
		{
			ID:                 "ronde-camp",
			Name:               "Ronde de sécurité du camp",
			Description:        "Vérification quotidienne des systèmes de survie.",
			Kind:               model.KindCamp,
			DefaultDurationMin: 30,
			DefaultDifficulty:  1,
			Items: []model.TemplateItem{
				{Label: "Réserve d'eau suffisante (> 3 jours)", Category: "eau", Critical: true},
				{Label: "Réserve de nourriture suffisante (> 3 jours)", Category: "alimentation", Critical: true},
				{Label: "Batteries du camp > 50 %", Category: "energie", Critical: true},
				{Label: "Liaison satellite testée", Category: "communication", Critical: true},
				{Label: "Robot assistant chargé", Category: "energie"},
				{Label: "Tentes et haubans en bon état", Category: "materiel"},
				{Label: "Pharmacie complète", Category: "sante"},
			},
		},
		{
			ID:                 "bilan-sante",
			Name:               "Bilan de santé quotidien",
			Description:        "Protocole médical à réaliser chaque matin.",
			Kind:               model.KindHealth,
			DefaultDurationMin: 15,
			DefaultDifficulty:  1,
			Items: []model.TemplateItem{
				{Label: "Fréquence cardiaque au repos", Category: "sante", Critical: true},
				{Label: "Tension artérielle", Category: "sante"},
				{Label: "Saturation en oxygène", Category: "sante"},
				{Label: "Température corporelle", Category: "sante", Critical: true},
				{Label: "Hydratation (au moins 2 L la veille)", Category: "eau", Critical: true},
				{Label: "Test de vigilance", Category: "sante", Critical: true, Auto: model.AutoVigilance},
				{Label: "Pas de blessure ni de douleur", Category: "sante"},
			},
		},
	}
}

// seedDemo crée quelques explorateurs au camp pour la démo.
func (s *Service) seedDemo() {
	now := s.now()
	for i, d := range []struct{ name, role string }{
		{"Alex", "Géologue"},
		{"Sam", "Médecin"},
		{"Robin", "Ingénieur·e énergie"},
	} {
		lat := s.cfg.CampLat + float64(i)*0.0002
		lon := s.cfg.CampLon - float64(i)*0.0002
		e := &model.Explorer{
			ID:        newID(),
			Name:      d.name,
			Role:      d.role,
			Status:    model.StatusCamp,
			Position:  &model.Position{Lat: lat, Lon: lon, At: now},
			CreatedAt: now,
		}
		s.st.Explorers[e.ID] = e
	}
}
