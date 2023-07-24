package main

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/docker/docker/api/types"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/docker/api/types/volume"
	"github.com/docker/docker/client"
	"github.com/docker/go-connections/nat"
	"main/proto"
)

type PolyphenyDockerClient struct {
	*client.Client
	uuid string
	internal string
}

func NewWithUUID(uuid string) (*PolyphenyDockerClient, error) {
	cli, err := client.NewClientWithOpts(client.WithAPIVersionNegotiation())

	if err != nil {
		return nil, err
	}

	networks, err := cli.NetworkList(context.Background(), types.NetworkListOptions{})

	if err != nil {
		return nil, err
	}

	internal := ""
	for _, network := range networks {
		if network.Name == "polypheny-internal" {
			internal = network.ID
		}
	}

	if internal == "" {
		resp, err := cli.NetworkCreate(context.Background(), "polypheny-internal", types.NetworkCreate{CheckDuplicate: true})
		if err != nil {
			return nil, err
		}
		internal = resp.ID
	}

	list, err := cli.ContainerList(context.Background(), types.ContainerListOptions{All: true})

	if err != nil {
		return nil, err
	}

	me := ""
	for _, container := range list {
		for _, name := range container.Names {
			if name == "/polypheny-docker-connector" {
				me = container.ID
				break
			}
		}
		if me != "" {
			break
		}
	}

	if me == "" {
		return nil, fmt.Errorf("Cannot find myself")
	}

	err = cli.NetworkConnect(context.Background(), internal, me, &network.EndpointSettings{})

	// Yes it is hacky to compare an error like that, but it is the best the API offers
	if err != nil && err.Error() != "Error response from daemon: endpoint with name polypheny-docker-connector already exists in network polypheny-internal" {
		return nil, err
	}

	return &PolyphenyDockerClient{Client: cli, uuid: uuid, internal: internal}, nil
}

func (cli *PolyphenyDockerClient) GetHostId() (string, error) {
	info, err := cli.Info(context.Background())

	if err != nil {
		return "", err
	}

	return info.ID, nil
}

func (cli *PolyphenyDockerClient) GetInternalIP(uuid string) (string, error) {
	container, err := cli.ContainerInspect(context.Background(), uuid)

	if err != nil {
		return "", err
	}

	ip := ""

	for k, settings := range container.NetworkSettings.Networks {
		if k == "polypheny-internal" {
			ip = settings.IPAddress
		}
	}

	if ip == "" {
		return "", fmt.Errorf("Unable to find IP address")
	}

	return ip, nil
}


func pullImage(cli *client.Client, imageName string) error {
	rc, err := cli.ImagePull(context.Background(), imageName, types.ImagePullOptions{})

	if err != nil {
		return err
	}

	r, err := cli.ImageLoad(context.Background(), rc, false)

	if err != nil {
		return err
	}

	r.Body.Close()
	rc.Close()

	return nil
}

func hasImageLocally(cli *client.Client, imageName string) bool {
	summary, err := cli.ImageList(context.Background(), types.ImageListOptions{All: true})

	if err != nil {
		return false
	}

	for _, image := range summary {
		for _, tag := range image.RepoTags {
			if tag == imageName {
				return true
			}
		}
	}

	return false
}

func (cli *PolyphenyDockerClient) CreateContainer(req *proto.CreateContainerRequest) *proto.CreateContainerResponse {

	if !strings.HasPrefix(req.ContainerName, fmt.Sprintf("polypheny_%s_", cli.uuid)) {
		return &proto.CreateContainerResponse{Error: "invalid container prefix"}
	}

	err := pullImage(cli.Client, req.ImageName)

	if err != nil && !hasImageLocally(cli.Client, req.ImageName) {
		return &proto.CreateContainerResponse{Error: err.Error()}
	}

	ports := make(nat.PortSet)
	ports2 := make(nat.PortMap)

	for _, portMap := range req.Ports.Mappings {
		p, err := nat.NewPort(portMap.Proto, strconv.Itoa(int(portMap.ContainerPort)))
		if err != nil {
			return &proto.CreateContainerResponse{Error: err.Error()}
		}
		ports[p] = struct{}{}
		bindings := make([]nat.PortBinding, 0)
		for _, portBinding := range portMap.Bindings {
			bindings = append(bindings, nat.PortBinding{HostIP: portBinding.HostIp, HostPort: strconv.Itoa(int(portBinding.HostPort))})
		}
		ports2[p] = bindings
	}

	env := make([]string, 0)

	for k, v := range req.EnvironmentVariables {
		env = append(env, fmt.Sprintf("%s=%s", k, v))
	}

	n := make(map[string]*network.EndpointSettings)
	n[cli.internal] = &network.EndpointSettings{}

	resp, err := cli.ContainerCreate(
		context.Background(),
		&container.Config{
			Cmd:          req.InitCommand.Strings,
			ExposedPorts: ports,
			Image:        req.ImageName,
			Env:          env,
		},
		&container.HostConfig{
			Binds:        req.Volumes.Strings,
			PortBindings: ports2,
		},
		&network.NetworkingConfig{EndpointsConfig: n},
		nil,
		req.ContainerName,
	)

	if err != nil {
		return &proto.CreateContainerResponse{Error: err.Error()}
	}

	err = cli.ContainerStart(context.Background(), resp.ID, types.ContainerStartOptions{})

	if err != nil {
		return &proto.CreateContainerResponse{Error: err.Error()}
	}

	return &proto.CreateContainerResponse{Uuid: resp.ID}
}

func (cli *PolyphenyDockerClient) StartContainer(req *proto.StartContainerRequest) *proto.StartContainerResponse {
	err := cli.ContainerStart(context.Background(), req.Uuid, types.ContainerStartOptions{})

	if err != nil {
		return &proto.StartContainerResponse{Error: err.Error()}
	}

	return &proto.StartContainerResponse{}
}

func (cli *PolyphenyDockerClient) InspectContainer(req *proto.InspectContainerRequest) *proto.InspectContainerResponse {
	info, err := cli.ContainerInspect(context.Background(), req.Uuid)

	if err != nil {
		return &proto.InspectContainerResponse{Error: err.Error()}
	}

	return &proto.InspectContainerResponse{Name: info.Name, Status: info.State.Status}
}

func (cli *PolyphenyDockerClient) StopContainer(req *proto.StopContainerRequest) *proto.StopContainerResponse {
	err := cli.ContainerStop(context.Background(), req.Uuid, container.StopOptions{})

	if err != nil {
		return &proto.StopContainerResponse{Error: err.Error()}
	}

	return &proto.StopContainerResponse{}
}

func (cli *PolyphenyDockerClient) DeleteContainer(req *proto.DeleteContainerRequest) *proto.DeleteContainerResponse {
	err := cli.ContainerRemove(context.Background(), req.Uuid, types.ContainerRemoveOptions{RemoveVolumes: true, Force: true})

	if err != nil {
		return &proto.DeleteContainerResponse{Error: err.Error()}
	}

	return &proto.DeleteContainerResponse{}
}

func (cli *PolyphenyDockerClient) ListContainers(req *proto.ListContainersRequest) *proto.ListContainersResponse {
	containers, err := cli.ContainerList(context.Background(), types.ContainerListOptions{All: true})

	if err != nil {
		return &proto.ListContainersResponse{Error: err.Error()}
	}

	res := make([]*proto.ContainerInfo, 0)
	match := fmt.Sprintf("/polypheny_%s_", cli.uuid)

	for _, c := range containers {
		if strings.HasPrefix(c.Names[0], match) {
			res = append(res, &proto.ContainerInfo{Uuid: c.ID, Name: strings.TrimPrefix(c.Names[0], "/"), Status: c.State}) /* TODO: also export c.Status?  Might be useful... */
		}
	}

	return &proto.ListContainersResponse{Containers: res}
}

func (cli *PolyphenyDockerClient) getPortMappings(uuid string) *proto.PortMapOrError {
	j, err := cli.ContainerInspect(context.Background(), uuid)

	if err != nil {
		return &proto.PortMapOrError{Result: &proto.PortMapOrError_Error{Error: err.Error()}}
	}

	portMaps := make([]*proto.PortMap, 0)

	for k, v := range j.NetworkSettings.Ports {
		r := &proto.PortMap{}
		r.ContainerPort = uint32(k.Int())
		r.Proto = k.Proto()
		bindings := make([]*proto.PortBinding, 0)

		for _, binding := range v {
			port, err := strconv.ParseUint(binding.HostPort, 10, 16)
			if err != nil {
				return &proto.PortMapOrError{Result: &proto.PortMapOrError_Error{Error: err.Error()}}
			}
			bindings = append(bindings, &proto.PortBinding{HostIp: binding.HostIP, HostPort: uint32(port)})
		}
		r.Bindings = bindings

		portMaps = append(portMaps, r)
	}

	return &proto.PortMapOrError{Result: &proto.PortMapOrError_Ok{Ok: &proto.PortMaps{Mappings: portMaps}}}
}

func (cli *PolyphenyDockerClient) GetPorts(req *proto.GetPortsRequest) *proto.GetPortsResponse {
	mappings := make(map[string]*proto.PortMapOrError)

	for _, uuid := range req.Uuid {
		mappings[uuid] = cli.getPortMappings(uuid)
	}

	return &proto.GetPortsResponse{Ports: mappings}
}

func (cli *PolyphenyDockerClient) ExecuteCommand(req *proto.ExecuteCommandRequest) *proto.ExecuteCommandResponse {
	id, err := cli.ContainerExecCreate(context.Background(), req.Uuid, types.ExecConfig{Cmd: req.Command.Strings})

	if err != nil {
		return &proto.ExecuteCommandResponse{Error: err.Error()}
	}

	err = cli.ContainerExecStart(context.Background(), id.ID, types.ExecStartCheck{})

	if err != nil {
		return &proto.ExecuteCommandResponse{Error: err.Error()}
	}

	for {
		status, err := cli.ContainerExecInspect(context.Background(), id.ID)

		if err != nil {
			return &proto.ExecuteCommandResponse{Error: err.Error()}
		}

		if !status.Running {
			return &proto.ExecuteCommandResponse{ExitCode: int32(status.ExitCode)}
		}
		/* TODO: Timeout */
	}
}

func (cli *PolyphenyDockerClient) CreateVolume(req *proto.CreateVolumeRequest) *proto.CreateVolumeResponse {
	_, err := cli.VolumeCreate(context.Background(), volume.CreateOptions{Driver: req.Driver, Name: req.Name, DriverOpts: req.Options})

	if err != nil {
		return &proto.CreateVolumeResponse{Error: err.Error()}
	}

	return &proto.CreateVolumeResponse{}
}

func (cli *PolyphenyDockerClient) DeleteVolume(req *proto.DeleteVolumeRequest) *proto.DeleteVolumeResponse {
	err := cli.VolumeRemove(context.Background(), req.Name, true)

	if err != nil {
		return &proto.DeleteVolumeResponse{Error: err.Error()}
	}

	return &proto.DeleteVolumeResponse{}
}

func (cli *PolyphenyDockerClient) PingRequest(req *proto.PingRequest) *proto.PingResponse {
	_, err := cli.Ping(context.Background())

	if err != nil {
		return &proto.PingResponse{Error: err.Error()}
	}

	return &proto.PingResponse{}
}
