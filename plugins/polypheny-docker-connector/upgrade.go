package main

import (
	"context"
	"fmt"
	"log"
	"strings"

	"github.com/docker/docker/api/types"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/docker/client"
	"main/proto"
)

func getClient() (*client.Client, error) {
	cli, err := client.NewClientWithOpts(client.WithAPIVersionNegotiation())

	if err != nil {
		return nil, err
	}

	return cli, nil
}

func getImageId(imageName string) (string, error) {
	cli, err := getClient()

	if err != nil {
		return "", err
	}

	summaries, err := cli.ImageList(context.Background(), types.ImageListOptions{All: true})

	if err != nil {
		return "", err
	}

	for _, summary := range summaries {
		for _, tag := range summary.RepoTags {
			if tag == imageName {
				return summary.ID, nil
			}
		}
	}

	return "", fmt.Errorf("No image with that name")
}

func getImageIdOfContainer(containerName string) (string, error) {
	cli, err := getClient()

	if err != nil {
		return "", err
	}

	containers, err := cli.ContainerList(context.Background(), types.ContainerListOptions{All: true})

	if err != nil {
		return "", err
	}

	for _, container := range containers {
		for _, name := range container.Names {
			if strings.TrimPrefix(name, "/") == containerName {
				return container.ImageID, nil
			}
		}
	}

	return "", fmt.Errorf("No container with that name")
}

func checkUpgrade(req *proto.UpgradeRequest) (*proto.UpgradeResponse, string) {
	cli, err := getClient()

	if err != nil {
		return &proto.UpgradeResponse{Error: err.Error()}, ""
	}

	err = pullImage(cli, req.ImageName)

	if err != nil {
		return &proto.UpgradeResponse{Error: err.Error()}, ""
	}

	resp, err := cli.ContainerCreate(
		context.Background(),
		&container.Config{
			Cmd:          []string{"upgrade"},
			Image:        req.ImageName,
		},
		&container.HostConfig{},
		&network.NetworkingConfig{},
		nil,
		"polypheny-docker-connector-upgrade",
	)

	if err != nil {
		return &proto.UpgradeResponse{Error: err.Error()}, ""
	}

	return &proto.UpgradeResponse{}, resp.ID
}

func startUpgrade(uuid string) {
	cli, err := getClient()

	if err != nil {
		log.Print(err)
		return
	}

	err = cli.ContainerStart(context.Background(), uuid, types.ContainerStartOptions{})

	if err != nil {
		log.Print(err)
		return
	}
}
