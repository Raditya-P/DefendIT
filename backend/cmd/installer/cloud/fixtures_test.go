package cloud

import "github.com/vxcontrol/cloud/models"

// The Cloud SDK still identifies the product's main stack and image by its upstream wire name.
var (
	mainImageComponent = func() models.ComponentType {
		for _, component := range models.AllComponentTypes {
			if component.ArtifactKind() == models.ArtifactKindFileImage {
				return component
			}
		}
		return ""
	}()
	mainProductStack = mainImageComponent.GetProductStack()
)

// updatesValidRequest is the smallest request the contract accepts, so a rejection is for the reason under test.
func updatesValidRequest() models.CheckUpdatesRequest {
	return models.CheckUpdatesRequest{
		InstallerVersion: "2.0.0",
		InstallerOS:      models.OSTypeLinux,
		InstallerArch:    models.ArchTypeAMD64,
		Strategy:         models.UpdateStrategyStable,
		Images: []models.ImageComponentInfo{{
			Component:  mainImageComponent,
			Status:     models.ComponentStatusRunning,
			OS:         models.OSTypeLinux,
			Arch:       models.ArchTypeAMD64,
			Repository: "ghcr.io/raditya-p/defendit",
			Tag:        "latest",
		}},
	}
}
