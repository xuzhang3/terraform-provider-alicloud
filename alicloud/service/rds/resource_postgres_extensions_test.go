package rds_test

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/aliyun/terraform-provider-alicloud/alicloud/acctest"
	"github.com/aliyun/terraform-provider-alicloud/alicloud/connectivity"
	"github.com/aliyun/terraform-provider-alicloud/alicloud/helper"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/retry"
	sdkacctest "github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"
)

const testAccRdsPostgresExtensionsExistingInstanceEnv = "ALICLOUD_RDS_POSTGRES_EXTENSIONS_TEST_INSTANCE_ID"

func TestAccAliCloudRdsPostgresExtensions_basic(t *testing.T) {
	name := "tf-testacc-pgext-" + sdkacctest.RandString(8)
	password := "Tf0!" + sdkacctest.RandString(16)
	secondExtension := "pgaudit"
	singleConfig := testAccRdsPostgresExtensionsConfig(name, password, true, testAccRdsPostgresExtensionsSingle)
	multipleConfig := testAccRdsPostgresExtensionsConfig(name, password, true, testAccRdsPostgresExtensionsMultiple)
	if os.Getenv(testAccRdsPostgresExtensionsExistingInstanceEnv) != "" {
		secondExtension = "pg_trgm"
		multipleConfig = testAccRdsPostgresExtensionsConfig(name, password, true, testAccRdsPostgresExtensionsExistingInstanceMultiple)
	}
	var originalLog string
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			acctest.PreCheckWithRegions(t, true, []connectivity.Region{connectivity.Hangzhou})
			acctest.PreCheck(t)
		},
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{
			tfversion.SkipBelow(tfversion.Version1_12_0),
		},
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: singleConfig,
				Check: resource.ComposeTestCheckFunc(
					testAccCheckRdsPostgresExtensionsResource("alicloud_rds_postgres_extensions.main", "pgcrypto"),
					resource.TestCheckNoResourceAttr("alicloud_rds_postgres_extensions.main", "id"),
					resource.TestCheckResourceAttr("data.alicloud_rds_postgres_extensions.all", "db_name", "appdb"),
					testAccCheckRdsPostgresExtensionsDataSource("data.alicloud_rds_postgres_extensions.all", "pgcrypto"),
					testAccCheckRdsPostgresExtensions(true, false, secondExtension, &originalLog),
				),
			},
			{
				Config: multipleConfig,
				Check: resource.ComposeTestCheckFunc(
					testAccCheckRdsPostgresExtensionsResource("alicloud_rds_postgres_extensions.main", "pgcrypto", secondExtension),
					testAccCheckRdsPostgresExtensionsDataSource("data.alicloud_rds_postgres_extensions.all", "pgcrypto", secondExtension),
					testAccCheckRdsPostgresExtensions(true, true, secondExtension, &originalLog),
				),
			},
			{
				Config: multipleConfig,
				Check:  testAccCheckRdsPostgresExtensions(true, true, secondExtension, &originalLog),
			},
			{
				Config: multipleConfig,
				Check: resource.ComposeTestCheckFunc(
					testAccCheckRdsPostgresExtensions(true, true, secondExtension, &originalLog),
					testAccDeleteRdsPostgresExtension("appdb", "pgcrypto"),
					testAccCheckRdsPostgresExtensions(false, true, secondExtension, &originalLog),
				),
			},
			{
				Config: multipleConfig,
				Check: resource.ComposeTestCheckFunc(
					testAccCheckRdsPostgresExtensionsResource("alicloud_rds_postgres_extensions.main", "pgcrypto", secondExtension),
					testAccCheckRdsPostgresExtensions(true, true, secondExtension, &originalLog),
				),
			},
			{
				ResourceName:                         "alicloud_rds_postgres_extensions.main",
				ImportState:                          true,
				ImportStateIdFunc:                    testAccRdsPostgresExtensionsImportID("alicloud_rds_postgres_extensions.main"),
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "db_name",
				ImportStateVerifyIgnore:              []string{"timeouts"},
			},
			{
				ResourceName:            "alicloud_rds_postgres_extensions.main",
				ImportState:             true,
				ImportStateKind:         resource.ImportBlockWithResourceIdentity,
				ImportStateIdFunc:       testAccRdsPostgresExtensionsImportID("alicloud_rds_postgres_extensions.main"),
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"extensions", "timeouts"},
			},
			{
				Config: testAccRdsPostgresExtensionsConfig(name, password, true, ""),
				Check:  testAccCheckRdsPostgresExtensions(false, false, secondExtension, &originalLog),
			},
		},
	})
}

func TestAccAliCloudRdsPostgresExtensions_missingPreload(t *testing.T) {
	name := "tf-testacc-pgext-" + sdkacctest.RandString(8)
	password := "Tf0!" + sdkacctest.RandString(16)
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			acctest.PreCheckWithRegions(t, true, []connectivity.Region{connectivity.Hangzhou})
			acctest.PreCheck(t)
		},
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(),
		Steps: []resource.TestStep{{
			Config:      testAccRdsPostgresExtensionsConfig(name, password, false, testAccRdsPostgresExtensionsPgAuditBatch),
			ExpectError: regexp.MustCompile(`(?s)pgAudit\s+prerequisite\s+not\s+satisfied:.*shared_preload_libraries.*pgaudit`),
		}},
	})
}

func testAccRdsPostgresExtensionsConfig(name, password string, preloaded bool, extensionConfig string) string {
	if instanceID := os.Getenv(testAccRdsPostgresExtensionsExistingInstanceEnv); instanceID != "" {
		if extensionConfig == "" {
			return "# No managed resources.\n"
		}
		database := os.Getenv("ALICLOUD_RDS_POSTGRES_EXTENSIONS_TEST_DB_NAME")
		account := os.Getenv("ALICLOUD_RDS_POSTGRES_EXTENSIONS_TEST_ACCOUNT_NAME")
		return strings.NewReplacer(
			"alicloud_db_instance.audit.id", strconv.Quote(instanceID),
			"alicloud_db_database.app.data_base_name", strconv.Quote(database),
			"alicloud_db_database.other.data_base_name", strconv.Quote(database),
			"alicloud_rds_account.audit.account_name", strconv.Quote(account),
			"create = \"30m\"", "create = \"5m\"",
			"update = \"30m\"", "update = \"5m\"",
		).Replace(extensionConfig)
	}
	preloadConfig := ""
	if preloaded {
		preloadConfig = `
  parameters {
    name  = "shared_preload_libraries"
    value = "'pg_stat_statements,auth_delay,auto_explain,pgaudit'"
  }
  force_restart = true`
	}
	return fmt.Sprintf(`
data "alicloud_db_zones" "audit" {
  engine                   = "PostgreSQL"
  engine_version           = "18.0"
  instance_charge_type     = "PostPaid"
  category                 = "HighAvailability"
  db_instance_storage_type = "cloud_essd"
}

data "alicloud_db_instance_classes" "audit" {
  zone_id                  = data.alicloud_db_zones.audit.zones[0].id
  engine                   = "PostgreSQL"
  engine_version           = "18.0"
  instance_charge_type     = "PostPaid"
  category                 = "HighAvailability"
  db_instance_storage_type = "cloud_essd"
}

resource "alicloud_vpc" "audit" {
  vpc_name   = %[1]q
  cidr_block = "192.168.0.0/16"
}

resource "alicloud_vswitch" "audit" {
  vswitch_name = %[1]q
  vpc_id       = alicloud_vpc.audit.id
  cidr_block   = "192.168.1.0/24"
  zone_id      = data.alicloud_db_zones.audit.zones[0].id
}

// RDS PostgreSQL on ECS requires this service-linked role before CreateDBInstance.
resource "alicloud_rds_service_linked_role" "audit" {
  service_name = "AliyunServiceRoleForRdsPgsqlOnEcs"
}

resource "alicloud_db_instance" "audit" {
  engine                   = "PostgreSQL"
  engine_version           = "18.0"
  category                 = "HighAvailability"
  db_instance_storage_type = "cloud_essd"
  instance_charge_type     = "Postpaid"
  instance_type            = data.alicloud_db_instance_classes.audit.instance_classes[0].instance_class
  instance_storage         = data.alicloud_db_instance_classes.audit.instance_classes[0].storage_range[0].min
  vswitch_id               = alicloud_vswitch.audit.id
  instance_name            = %[1]q
  depends_on               = [alicloud_rds_service_linked_role.audit]
%[3]s
}

resource "alicloud_rds_account" "audit" {
  db_instance_id   = alicloud_db_instance.audit.id
  account_name     = "auditadmin"
  account_type     = "Super"
  account_password = %[2]q
}

resource "alicloud_db_database" "app" {
  instance_id       = alicloud_db_instance.audit.id
  data_base_name    = "appdb"
  character_set     = "UTF8"
  account_name      = alicloud_rds_account.audit.account_name
  account_privilege = "DBOwner"
}

resource "alicloud_db_database" "other" {
  instance_id       = alicloud_db_instance.audit.id
  data_base_name    = "otherdb"
  character_set     = "UTF8"
  account_name      = alicloud_rds_account.audit.account_name
  account_privilege = "DBOwner"
}

%[4]s
`, name, password, preloadConfig, extensionConfig)
}

const testAccRdsPostgresExtensionsSingle = `
resource "alicloud_rds_postgres_extensions" "main" {
  db_instance_id = alicloud_db_instance.audit.id
  db_name        = alicloud_db_database.app.data_base_name
  extensions     = ["pgcrypto"]
  account_name   = alicloud_rds_account.audit.account_name

  timeouts {
    create = "30m"
    read   = "5m"
    update = "30m"
    delete = "10m"
  }
}

data "alicloud_rds_postgres_extensions" "all" {
  db_instance_id = alicloud_rds_postgres_extensions.main.db_instance_id
  db_name        = alicloud_rds_postgres_extensions.main.db_name
}
`

const testAccRdsPostgresExtensionsMultiple = `
resource "alicloud_rds_postgres_extensions" "main" {
  db_instance_id = alicloud_db_instance.audit.id
  db_name        = alicloud_db_database.app.data_base_name
  extensions     = ["pgcrypto", "pgaudit"]
  account_name   = alicloud_rds_account.audit.account_name

  timeouts {
    create = "30m"
    read   = "5m"
    update = "30m"
    delete = "10m"
  }
}

data "alicloud_rds_postgres_extensions" "all" {
  db_instance_id = alicloud_rds_postgres_extensions.main.db_instance_id
  db_name        = alicloud_rds_postgres_extensions.main.db_name
}
`

const testAccRdsPostgresExtensionsExistingInstanceMultiple = `
resource "alicloud_rds_postgres_extensions" "main" {
  db_instance_id = alicloud_db_instance.audit.id
  db_name        = alicloud_db_database.app.data_base_name
  extensions     = ["pgcrypto", "pg_trgm"]
  account_name   = alicloud_rds_account.audit.account_name

  timeouts {
    create = "5m"
    read   = "1m"
    update = "5m"
    delete = "5m"
  }
}

data "alicloud_rds_postgres_extensions" "all" {
  db_instance_id = alicloud_rds_postgres_extensions.main.db_instance_id
  db_name        = alicloud_rds_postgres_extensions.main.db_name
}
`

const testAccRdsPostgresExtensionsPgAuditBatch = `
resource "alicloud_rds_postgres_extensions" "main" {
  db_instance_id = alicloud_db_instance.audit.id
  db_name        = alicloud_db_database.other.data_base_name
  extensions     = ["pgcrypto", "pgaudit"]
  account_name   = alicloud_rds_account.audit.account_name
}
`

func testAccCheckRdsPostgresExtensionsResource(resourceName string, extensionNames ...string) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		rs, ok := state.RootModule().Resources[resourceName]
		if !ok {
			return fmt.Errorf("%s is missing from state", resourceName)
		}
		got, err := testAccRdsPostgresExtensionsStateNames(rs)
		if err != nil {
			return err
		}
		want := append([]string(nil), extensionNames...)
		sort.Strings(want)
		if strings.Join(got, ",") != strings.Join(want, ",") {
			return fmt.Errorf("%s extensions=%v, want %v", resourceName, got, want)
		}
		return nil
	}
}

func testAccCheckRdsPostgresExtensionsDataSource(resourceName string, extensionNames ...string) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		rs, ok := state.RootModule().Resources[resourceName]
		if !ok {
			return fmt.Errorf("%s is missing from state", resourceName)
		}
		count, err := strconv.Atoi(rs.Primary.Attributes["installed_extensions.#"])
		if err != nil {
			return fmt.Errorf("%s has no valid installed_extensions list: %w", resourceName, err)
		}
		for _, extensionName := range extensionNames {
			found := false
			for i := 0; i < count; i++ {
				prefix := fmt.Sprintf("installed_extensions.%d.", i)
				if rs.Primary.Attributes[prefix+"name"] != extensionName {
					continue
				}
				found = true
				if rs.Primary.Attributes[prefix+"installed_version"] == "" || rs.Primary.Attributes[prefix+"owner"] == "" {
					return fmt.Errorf("%s is missing installed extension details: %v", extensionName, rs.Primary.Attributes)
				}
				break
			}
			if !found {
				return fmt.Errorf("installed extension %s is missing from %s", extensionName, resourceName)
			}
		}
		return nil
	}
}

func testAccRdsPostgresExtensionsImportID(resourceName string) resource.ImportStateIdFunc {
	return func(state *terraform.State) (string, error) {
		rs, ok := state.RootModule().Resources[resourceName]
		if !ok {
			return "", fmt.Errorf("%s is missing from state", resourceName)
		}
		names, err := testAccRdsPostgresExtensionsStateNames(rs)
		if err != nil {
			return "", err
		}
		instanceID := rs.Primary.Attributes["db_instance_id"]
		database := rs.Primary.Attributes["db_name"]
		if instanceID == "" || database == "" || len(names) == 0 {
			return "", fmt.Errorf("%s has incomplete import identity", resourceName)
		}
		return fmt.Sprintf("%s:%s:%s", instanceID, database, strings.Join(names, ",")), nil
	}
}

func testAccRdsPostgresExtensionsStateNames(rs *terraform.ResourceState) ([]string, error) {
	count, err := strconv.Atoi(rs.Primary.Attributes["extensions.#"])
	if err != nil {
		return nil, fmt.Errorf("extensions count is invalid: %w", err)
	}
	names := make([]string, 0, count)
	for key, value := range rs.Primary.Attributes {
		if !strings.HasPrefix(key, "extensions.") || key == "extensions.#" {
			continue
		}
		element := strings.TrimPrefix(key, "extensions.")
		if strings.Contains(element, ".") {
			continue
		}
		if value != "" {
			names = append(names, value)
		}
	}
	sort.Strings(names)
	if len(names) != count {
		return nil, fmt.Errorf("extensions count is %d, but found values %v", count, names)
	}
	return names, nil
}

func testAccRdsPostgresExtensionInstalled(client *connectivity.AliyunClient, instanceID, database, extensionName string) (bool, error) {
	response, err := client.RpcPost("rds", "2014-08-15", "DescribePostgresExtensions", map[string]interface{}{}, map[string]interface{}{
		"DBInstanceId": instanceID,
		"DBName":       database,
	}, true)
	if err != nil {
		return false, err
	}
	extensions, ok := response["InstalledExtensions"].([]interface{})
	if !ok {
		return false, fmt.Errorf("missing InstalledExtensions: %v", response)
	}
	for _, item := range extensions {
		extension, ok := item.(map[string]interface{})
		if !ok {
			return false, fmt.Errorf("invalid extension entry: %v", item)
		}
		if extension["Name"] == extensionName {
			return true, nil
		}
	}
	return false, nil
}

func testAccDeleteRdsPostgresExtension(database, extensionName string) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		instanceID, err := testAccRdsPostgresExtensionsInstanceID(state)
		if err != nil {
			return err
		}
		client := acctest.Provider.Meta().(*connectivity.AliyunClient)
		_, err = client.RpcPost("rds", "2014-08-15", "DeletePostgresExtensions", map[string]interface{}{}, map[string]interface{}{
			"DBInstanceId": instanceID,
			"DBNames":      database,
			"Extensions":   extensionName,
			"ClientToken":  helper.BuildClientToken("TestAccDeletePostgresExtensions"),
		}, true)
		if err != nil {
			return err
		}
		stateConf := &retry.StateChangeConf{
			Pending:    []string{"Pending"},
			Target:     []string{"Completed"},
			Timeout:    10 * time.Minute,
			MinTimeout: 2 * time.Second,
			Refresh: func() (interface{}, string, error) {
				installed, err := testAccRdsPostgresExtensionInstalled(client, instanceID, database, extensionName)
				if err != nil {
					return nil, "", err
				}
				if !installed {
					return nil, "Completed", nil
				}
				return nil, "Pending", nil
			},
		}
		_, err = stateConf.WaitForStateContext(context.Background())
		return err
	}
}

func testAccRdsPostgresExtensionsInstanceID(state *terraform.State) (string, error) {
	if instanceID := os.Getenv(testAccRdsPostgresExtensionsExistingInstanceEnv); instanceID != "" {
		return instanceID, nil
	}
	instance, ok := state.RootModule().Resources["alicloud_db_instance.audit"]
	if !ok {
		return "", fmt.Errorf("instance is missing from state")
	}
	return instance.Primary.ID, nil
}

func testAccCheckRdsPostgresExtensions(cryptoInstalled, secondInstalled bool, secondExtension string, originalLog *string) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		instanceID, err := testAccRdsPostgresExtensionsInstanceID(state)
		if err != nil {
			return err
		}
		client := acctest.Provider.Meta().(*connectivity.AliyunClient)
		targets := []struct {
			database      string
			extensionName string
			want          bool
		}{
			{database: "appdb", extensionName: "pgcrypto", want: cryptoInstalled},
			{database: "appdb", extensionName: secondExtension, want: secondInstalled},
		}
		for _, target := range targets {
			installed, err := testAccRdsPostgresExtensionInstalled(client, instanceID, target.database, target.extensionName)
			if err != nil {
				return err
			}
			if installed != target.want {
				return fmt.Errorf("database %s extension %s: installed=%t, expected %t", target.database, target.extensionName, installed, target.want)
			}
		}
		response, err := client.RpcPost("rds", "2014-08-15", "DescribeDBInstanceAttribute", map[string]interface{}{}, map[string]interface{}{"DBInstanceId": instanceID}, true)
		if err != nil {
			return err
		}
		items, ok := response["Items"].(map[string]interface{})
		if !ok {
			return fmt.Errorf("missing instance Items")
		}
		instances, ok := items["DBInstanceAttribute"].([]interface{})
		if !ok || len(instances) != 1 {
			return fmt.Errorf("missing DBInstanceAttribute")
		}
		attributes, ok := instances[0].(map[string]interface{})
		if !ok || attributes["DBInstanceStatus"] != "Running" {
			return fmt.Errorf("instance is not Running after extension reconciliation: %v", instances[0])
		}
		response, err = client.RpcPost("rds", "2014-08-15", "DescribeParameters", map[string]interface{}{}, map[string]interface{}{"DBInstanceId": instanceID}, true)
		if err != nil {
			return err
		}
		running, ok := response["RunningParameters"].(map[string]interface{})
		if !ok {
			return fmt.Errorf("missing RunningParameters")
		}
		parameters, ok := running["DBInstanceParameter"].([]interface{})
		if !ok {
			return fmt.Errorf("missing DBInstanceParameter")
		}
		logFound := false
		preloadFound := false
		for _, raw := range parameters {
			parameter, ok := raw.(map[string]interface{})
			if !ok {
				return fmt.Errorf("invalid instance parameter entry: %v", raw)
			}
			name := parameter["ParameterName"]
			if name != "pgaudit.log" && name != "shared_preload_libraries" {
				continue
			}
			value, ok := parameter["ParameterValue"].(string)
			if !ok {
				return fmt.Errorf("invalid value for instance parameter %v", name)
			}
			switch name {
			case "pgaudit.log":
				logFound = true
				if *originalLog == "" {
					if value != "none" {
						return fmt.Errorf("extension resources must not enable audit classes: pgaudit.log=%q", value)
					}
					*originalLog = value
				} else if value != *originalLog {
					return fmt.Errorf("extension resources must not modify pgaudit.log: %q -> %q", *originalLog, value)
				}
			case "shared_preload_libraries":
				preloadFound = true
				loaded := false
				for _, library := range strings.Split(strings.Trim(value, "'\""), ",") {
					if strings.TrimSpace(library) == "pgaudit" {
						loaded = true
					}
				}
				if !loaded {
					return fmt.Errorf("pgaudit is missing from shared_preload_libraries: %q", value)
				}
			}
		}
		if !logFound {
			return fmt.Errorf("running parameter pgaudit.log not found")
		}
		if !preloadFound {
			return fmt.Errorf("running parameter shared_preload_libraries not found")
		}
		return nil
	}
}
